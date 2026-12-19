package cc.schizoware.alicertc

import android.app.*
import android.content.*
import android.net.*
import android.os.*
import cc.schizoware.alicertc.core.mobile.Listener
import cc.schizoware.alicertc.core.mobile.Mobile
import org.json.JSONObject
import java.io.File
import java.io.IOException
import java.net.InetAddress
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

data class LogEntry(val time: String, val level: String, val message: String) {
 fun formatted(): String = "$time [$level] $message"
}

/**
 * Runs the tunnel. The Go core (Mobile) lives in this process: in VPN mode it
 * gets the TUN descriptor directly, in proxy mode it only opens the local SOCKS5
 * port. Progress arrives as event lines through [Listener].
 */
class ConnectionService : VpnService() {
 companion object {
  const val START = "cc.schizoware.alicertc.CONNECT"
  const val STOP = "cc.schizoware.alicertc.STOP"
  const val UPDATE = "cc.schizoware.alicertc.STATE"

  @Volatile var running = false
  @Volatile var connected = false
  @Volatile var status = "Отключено"
  /** System.currentTimeMillis() of the moment the tunnel came up, 0 if down. */
  @Volatile var since = 0L
  @Volatile var activeProfileId = ""
  @Volatile var activeMode = SettingsStore.MODE_VPN
  @Volatile var exitIp = ""
  /** Exit location of the running tunnel, null until looked up. */
  @Volatile var geo: Geo? = null

  private const val MAX_LOGS = 400
  private val history = ArrayDeque<LogEntry>()
  private val timeFmt = SimpleDateFormat("HH:mm:ss", Locale.ROOT)

  @Synchronized fun logEntries(): List<LogEntry> = history.toList()
  @Synchronized fun logText(): String = history.joinToString("\n") { it.formatted() }
  @Synchronized fun clearLogs() { history.clear() }
  @Synchronized fun appendLog(level: String, msg: String) {
   if (history.size >= MAX_LOGS) history.removeFirst()
   history.addLast(LogEntry(timeFmt.format(Date()), level, msg))
  }
 }

 private val channel = "alice-call-connection"
 private val notice = 73
 @Volatile private var wanted = false
 private var descriptor: ParcelFileDescriptor? = null
 private lateinit var wake: PowerManager.WakeLock
 private var stationTitle = "Туннель"

 override fun onCreate() {
  super.onCreate()
  val nm = getSystemService(NOTIFICATION_SERVICE) as NotificationManager
  nm.createNotificationChannel(NotificationChannel(channel, "Подключение", NotificationManager.IMPORTANCE_LOW))
  wake = (getSystemService(POWER_SERVICE) as PowerManager)
   .newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "$packageName:call")
   .apply { setReferenceCounted(false) }
 }

 private fun notification(text: String): Notification {
  val phase = when {
   connected -> StatusNotification.Phase.SECURED
   status.startsWith("Переподключение") -> StatusNotification.Phase.RECONNECTING
   else -> StatusNotification.Phase.CONNECTING
  }
  return StatusNotification.build(
   this, channel,
   StatusNotification.Snapshot(
    phase = phase,
    status = text,
    station = stationTitle,
    proxy = activeMode == SettingsStore.MODE_PROXY,
    socksPort = SettingsStore.socksPort(this),
    since = since,
    geo = geo,
   ),
  )
 }

 private fun renotify() {
  if (running) (getSystemService(NOTIFICATION_SERVICE) as NotificationManager).notify(notice, notification(status))
 }

 private fun broadcast() {
  sendBroadcast(Intent(UPDATE).setPackage(packageName))
  StatusTileService.refresh(this)
 }

 private fun state(text: String, ready: Boolean = false, level: String = "INFO") {
  status = text
  if (!ready) geo = null
  connected = ready
  if (ready && since == 0L) since = System.currentTimeMillis()
  if (!ready) since = 0L
  appendLog(level, text)
  (getSystemService(NOTIFICATION_SERVICE) as NotificationManager).notify(notice, notification(text))
  broadcast()
 }

 override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
  if (intent?.action == STOP) {
   wanted = false
   status = "Отключение…"
   appendLog("INFO", "Остановка соединения")
   broadcast()
   // Mobile.stop waits for the core; CORE_STOPPED then finishes the service.
   Thread({ Mobile.stop(); if (!Mobile.running()) finish(false) }, "yartc-stop").start()
   return START_NOT_STICKY
  }
  val mode = SettingsStore.mode(this)
  if (mode == SettingsStore.MODE_VPN && prepare(this) != null) {
   stopSelf()
   return START_NOT_STICKY
  }
  if (wanted || running) return START_NOT_STICKY

  val profile = ProfileStore.active(this)
  stationTitle = profile?.label ?: "Подключение"
  activeProfileId = profile?.id ?: ""
  activeMode = mode
  exitIp = profile?.exitIp ?: ""
  geo = null
  wanted = true
  running = true
  since = 0
  if (!SettingsStore.keepLogAfterDisconnect(this)) clearLogs()
  appendLog("INFO", "Запуск (${if (mode == SettingsStore.MODE_PROXY) "PROXY" else "VPN"}): $stationTitle")
  startForeground(notice, notification("Подключение…"))
  Thread({ connect(mode) }, "yartc-core").start()
  return START_NOT_STICKY
 }

 private fun connect(mode: String) {
  try {
   state("Создаю защищённый канал…")
   val profile = ProfileStore.active(this)
   val cfg = if (profile != null) JSONObject(profile.config.toString()) else Vault.load(this)
   Vault.validate(cfg)
   val port = SettingsStore.socksPort(this)
   cfg.put("listen", "127.0.0.1:$port")
   cfg.put("replay_file", File(filesDir, "accepted-calls.private.json").absolutePath)
   cfg.put("ca_file", NativeEnvironment.configure(this).absolutePath)
   wake.acquire(6 * 3600000L)
   val listener = CoreListener(mode, port)
   if (mode == SettingsStore.MODE_PROXY) {
    Mobile.startProxy(cfg.toString(), listener)
   } else {
    val tun = establish()
    Mobile.startVPN(cfg.toString(), tun.fd.toLong(), listener)
   }
  } catch (e: Exception) {
   appendLog("ERR", e.message ?: "Ошибка подключения")
   state("Не удалось подключиться. Проверьте сеть и сессию.", false, "ERR")
   finish(true)
  }
 }

 /** Receives the core's event lines on a Go thread. */
 private inner class CoreListener(private val mode: String, private val port: Int) : Listener {
  override fun onEvent(line: String) {
   val level = when {
    line.startsWith("ERROR") || line.contains("FAIL", true) -> "ERR"
    line.contains("RECONNECT", true) || line.contains("CLOSED", true) -> "WARN"
    else -> "CORE"
   }
   appendLog(level, line)
   if (line == "CORE_STOPPED") {
    finish(wanted)
    return
   }
   if (!wanted) return
   when {
    line == "SIP_REGISTERED" -> state("Сессия зарегистрирована…")
    line == "OWN_CALL_ROUTE_READY" -> state("Соединяюсь с колонкой…")
    line == "OWN_CALL_ESTABLISHED" -> state("Проверяю защищённый канал…")
    line.startsWith("SOCKS_PROXY_READY ") -> {
     state(if (mode == SettingsStore.MODE_PROXY) "PROXY активен (127.0.0.1:$port)" else "Подключено", true)
     resolveGeoAsync(port)
    }
    line == "CALL_RECONNECTING" || line == "CALL_CLOSED" -> state("Переподключение…", false, "WARN")
    else -> broadcast()
   }
  }
 }

 @Synchronized private fun finish(failed: Boolean) {
  if (!running) return
  wanted = false
  closeTunnel()
  running = false
  connected = false
  since = 0
  geo = null
  if (wake.isHeld) wake.release()
  status = if (failed) "Соединение прервано" else "Отключено"
  if (!SettingsStore.keepLogAfterDisconnect(this)) clearLogs() else appendLog("INFO", "Отключено")
  broadcast()
  stopForeground(STOP_FOREGROUND_REMOVE)
  stopSelf()
 }

 /**
  * Finds the exit country and city through the core's SOCKS5 port (ipinfo.io,
  * then ipwho.is), falling back to the bare IP from api.ipify.org.
  */
 private fun resolveGeoAsync(port: Int) {
  val pid = activeProfileId
  Thread({
   val found = try {
    Geo.lookup(port)
   } catch (e: Exception) {
    appendLog("WARN", "Геолокация недоступна: ${e.message}")
    try { Geo(Mobile.exitIP(port.toLong())) } catch (_: Exception) { null }
   }
   if (found == null || found.ip.isBlank() || !connected) return@Thread
   geo = found
   exitIp = found.ip
   if (pid.isNotEmpty()) ProfileStore.updateExitIp(this, pid, found.ip)
   if (found.country.isNotEmpty()) Geo.remember(this, pid, found)
   appendLog("INFO", "Выход: ${found.place()} (${found.ip})")
   renotify()
   broadcast()
  }, "yartc-geo").start()
 }

 private fun establish(): ParcelFileDescriptor {
  val builder = Builder()
   .setSession(stationTitle)
   .setMtu(1400)
   .addAddress("10.77.0.2", 32)
   .addDnsServer("1.1.1.1")
   .setBlocking(false)
   .setMetered(false)

  if (SettingsStore.bypassLan(this)) {
   if (Build.VERSION.SDK_INT >= 33) {
    builder.addRoute("0.0.0.0", 0)
    for ((addr, prefix) in LAN_PREFIXES) {
     try { builder.excludeRoute(IpPrefix(InetAddress.getByName(addr), prefix)) } catch (_: Exception) {}
    }
   } else {
    for ((addr, prefix) in NON_LAN_ROUTES) builder.addRoute(addr, prefix)
   }
  } else {
   builder.addRoute("0.0.0.0", 0)
  }

  // The app itself always bypasses the tunnel: the core's own call traffic
  // must not loop back into it.
  val pkgs = SettingsStore.perAppPackages(this)
  when (SettingsStore.perAppMode(this)) {
   SettingsStore.PER_APP_INCLUDE -> {
    if (pkgs.isEmpty()) builder.addDisallowedApplication(packageName)
    else for (p in pkgs) if (p != packageName) try { builder.addAllowedApplication(p) } catch (_: Exception) {}
   }
   SettingsStore.PER_APP_EXCLUDE -> {
    builder.addDisallowedApplication(packageName)
    for (p in pkgs) try { builder.addDisallowedApplication(p) } catch (_: Exception) {}
   }
   else -> builder.addDisallowedApplication(packageName)
  }
  val pfd = builder.establish() ?: throw IOException("Нет разрешения VPN")
  descriptor = pfd
  return pfd
 }

 @Synchronized private fun closeTunnel() {
  try { descriptor?.close() } catch (_: IOException) {}
  descriptor = null
 }

 override fun onRevoke() {
  wanted = false
  Thread({ Mobile.stop() }, "yartc-stop").start()
 }

 override fun onDestroy() {
  wanted = false
  if (Mobile.running()) Thread({ Mobile.stop() }, "yartc-stop").start()
  closeTunnel()
  if (wake.isHeld) wake.release()
  running = false
  connected = false
  super.onDestroy()
 }
}

private val LAN_PREFIXES = arrayOf(
 "10.0.0.0" to 8, "127.0.0.0" to 8, "169.254.0.0" to 16, "172.16.0.0" to 12, "192.168.0.0" to 16
)

// IPv4 public prefixes without 10/8, 127/8, 169.254/16, 172.16/12 and 192.168/16, for API 29-32.
private val NON_LAN_ROUTES = arrayOf(
 "0.0.0.0" to 5, "8.0.0.0" to 7, "11.0.0.0" to 8, "12.0.0.0" to 6,
 "16.0.0.0" to 4, "32.0.0.0" to 3, "64.0.0.0" to 2, "128.0.0.0" to 3,
 "160.0.0.0" to 5, "168.0.0.0" to 8, "169.0.0.0" to 9, "169.128.0.0" to 10,
 "169.192.0.0" to 11, "169.224.0.0" to 12, "169.240.0.0" to 13, "169.248.0.0" to 14,
 "169.252.0.0" to 15, "169.255.0.0" to 16, "170.0.0.0" to 7, "172.0.0.0" to 12,
 "172.32.0.0" to 11, "172.64.0.0" to 10, "172.128.0.0" to 9, "173.0.0.0" to 8,
 "174.0.0.0" to 7, "176.0.0.0" to 4, "192.0.0.0" to 9, "192.128.0.0" to 11,
 "192.160.0.0" to 13, "192.169.0.0" to 16, "192.170.0.0" to 15, "192.172.0.0" to 14,
 "192.176.0.0" to 12, "192.192.0.0" to 10, "193.0.0.0" to 8, "194.0.0.0" to 7,
 "196.0.0.0" to 6, "200.0.0.0" to 5, "208.0.0.0" to 4, "224.0.0.0" to 3
)
