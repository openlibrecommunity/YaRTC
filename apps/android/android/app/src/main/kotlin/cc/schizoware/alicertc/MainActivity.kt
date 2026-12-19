package cc.schizoware.alicertc

import android.Manifest
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.Canvas
import android.net.Uri
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import cc.schizoware.alicertc.core.mobile.Mobile
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.EventChannel
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.File
import java.util.concurrent.Executors

/**
 * Hosts the Flutter UI. Everything the UI needs from Android goes through two
 * channels: "yartc/core" (calls, answered off the main thread where they
 * block) and "yartc/events" (state changes and incoming pairing links).
 */
class MainActivity : FlutterActivity() {
 private val executor = Executors.newCachedThreadPool()
 private val main = Handler(Looper.getMainLooper())
 private var events: EventChannel.EventSink? = null
 private var pendingLink: String? = null
 private var pendingResult: MethodChannel.Result? = null
 @Volatile private var login: YandexLogin? = null

 private val stateReceiver = object : BroadcastReceiver() {
  override fun onReceive(c: Context, i: Intent) = emit("state", stateMap())
 }

 override fun onCreate(savedInstanceState: Bundle?) {
  super.onCreate(savedInstanceState)
  // Files that yartc-cloud or older versions left for the app to pick up.
  try {
   val pending = File(filesDir, "incoming.private.json")
   if (pending.exists()) {
    try {
     require(pending.length() <= 65536)
     ProfileStore.addOrUpdate(this, JSONObject(pending.readText()))
    } finally {
     pending.delete()
    }
   }
   CloudSdk.consumePending(this)
   Vault.migrate(this)
  } catch (_: Exception) {
  }
  if (savedInstanceState == null) pendingLink = intent?.data?.toString()
 }

 override fun onNewIntent(intent: Intent) {
  super.onNewIntent(intent)
  setIntent(intent)
  intent.data?.toString()?.let { if (events != null) emit("pair", it) else pendingLink = it }
 }

 override fun onStart() {
  super.onStart()
  if (Build.VERSION.SDK_INT >= 33) {
   registerReceiver(stateReceiver, IntentFilter(ConnectionService.UPDATE), Context.RECEIVER_NOT_EXPORTED)
  } else {
   registerReceiver(stateReceiver, IntentFilter(ConnectionService.UPDATE))
  }
  emit("state", stateMap())
 }

 override fun onStop() {
  try { unregisterReceiver(stateReceiver) } catch (_: Exception) {}
  super.onStop()
 }

 override fun onDestroy() {
  login = null
  executor.shutdown()
  super.onDestroy()
 }

 override fun configureFlutterEngine(engine: FlutterEngine) {
  super.configureFlutterEngine(engine)
  EventChannel(engine.dartExecutor.binaryMessenger, "yartc/events").setStreamHandler(object : EventChannel.StreamHandler {
   override fun onListen(arguments: Any?, sink: EventChannel.EventSink) {
    events = sink
    emit("state", stateMap())
    pendingLink?.let { emit("pair", it) }
    pendingLink = null
   }
   override fun onCancel(arguments: Any?) { events = null }
  })
  MethodChannel(engine.dartExecutor.binaryMessenger, "yartc/core").setMethodCallHandler(::handle)
 }

 private fun emit(type: String, data: Any?) {
  main.post { events?.success(mapOf("type" to type, "data" to data)) }
 }

 /** Runs a blocking call on a worker thread; exceptions become PlatformExceptions with a readable message. */
 private fun background(result: MethodChannel.Result, work: () -> Any?) {
  executor.execute {
   val outcome = try {
    Result.success(work())
   } catch (e: Exception) {
    Result.failure(e)
   }
   main.post {
    outcome.fold(
     { result.success(it) },
     { result.error("failed", it.message?.take(200) ?: "Ошибка", null) }
    )
   }
  }
 }

 private fun handle(call: MethodCall, result: MethodChannel.Result) {
  when (call.method) {
   "state" -> result.success(stateMap())
   "connect" -> connect(result)
   "disconnect" -> {
    startService(Intent(this, ConnectionService::class.java).setAction(ConnectionService.STOP))
    result.success(null)
   }
   "logs" -> result.success(ConnectionService.logEntries().map { mapOf("time" to it.time, "level" to it.level, "message" to it.message) })
   "clearLogs" -> { ConnectionService.clearLogs(); result.success(null) }

   "profiles" -> background(result) { profilesMap() }
   "setActive" -> background(result) { requireIdle(); ProfileStore.setActive(this, call.argument<String>("id")!!); null }
   "rename" -> background(result) { ProfileStore.rename(this, call.argument<String>("id")!!, call.argument<String>("label")!!); null }
   "speakers" -> background(result) { Speakers.list(this) }
   "setSpeaker" -> background(result) { ProfileStore.setSpeaker(this, call.argument<String>("id")!!, call.argument<String>("speaker") ?: ""); null }
   "removeProfile" -> background(result) { requireIdle(); ProfileStore.remove(this, call.argument<String>("id")!!); null }

   "account" -> background(result) {
    val map = accountMap()
    // Accounts signed in before the avatar could be fetched get another try,
    // once per launch; the UI reloads the account when it lands.
    if (map != null && map["avatar"] == null && !avatarTried) {
     avatarTried = true
     executor.execute {
      try { if (AccountStore.refreshProfile(this)) emit("account", null) } catch (_: Exception) {}
     }
    }
    map
   }
   "systemColors" -> result.success(systemColors())
   // Where the phone itself goes out to the internet, bypassing the tunnel.
   "localGeo" -> background(result) { Geo.lookup(0).toMap() }
   "logout" -> background(result) { requireIdle(); AccountStore.clear(this); null }
   "loginStart" -> background(result) {
    requireIdle()
    val l = YandexLogin(this)
    login = l
    l.start()
   }
   "loginPoll" -> background(result) { login?.poll() ?: throw IllegalStateException("Вход отменён") }
   "loginCancel" -> { login = null; result.success(null) }

   "pairInspect" -> background(result) {
    val p = Pairing.parseLink(call.argument<String>("link")!!)
    mapOf("url" to p.url, "pin" to p.pin, "local" to p.local)
   }
   "pairPrepare" -> background(result) {
    requireIdle()
    val draft = Pairing.prepare(this, call.argument<String>("link")!!, call.argument<Boolean>("external") ?: false)
    Vault.save(this, draft, "pair_draft")
    mapOf("label" to draft.optString("station_label", ""), "loggedIn" to AccountStore.isLoggedIn(this))
   }
   "pairFinish" -> background(result) { Pairing.finish(this) }

   "settings" -> result.success(settingsMap())
   "setSetting" -> {
    try {
     setSetting(call.argument<String>("key")!!, call.argument<Any>("value"))
     result.success(settingsMap())
    } catch (e: Exception) {
     result.error("failed", e.message, null)
    }
   }
   "apps" -> background(result) { installedApps() }

   "pickFile" -> {
    pendingResult?.error("cancelled", "Выбор файла отменён", null)
    pendingResult = result
    @Suppress("DEPRECATION")
    startActivityForResult(Intent(Intent.ACTION_OPEN_DOCUMENT).apply {
     type = "*/*"
     addCategory(Intent.CATEGORY_OPENABLE)
    }, REQUEST_FILE)
   }
   "exportCloud" -> background(result) {
    val file = try {
     CloudSdk.exportForAdb(this)
    } catch (_: Exception) {
     val acc = Vault.load(this, "account")
     CloudSdk.prepareOnLogin(this, acc.optString("token"), acc.optString("login"))
    }
    SettingsStore.setCloudSent(this, true)
    file.absolutePath
   }

   "checkUpdate" -> background(result) {
    UpdateChecker.checkLatest(this)?.let { mapOf("version" to it.version, "url" to it.url, "notes" to it.notes) }
   }
   "version" -> result.success(UpdateChecker.currentVersion(this))
   "openUrl" -> {
    try {
     val uri = Uri.parse(call.argument<String>("url")!!)
     require(uri.scheme == "https" && !uri.host.isNullOrEmpty())
     startActivity(Intent(Intent.ACTION_VIEW, uri).addCategory(Intent.CATEGORY_BROWSABLE))
     result.success(true)
    } catch (_: Exception) {
     result.success(false)
    }
   }
   "qr" -> background(result) { Mobile.qr(call.argument<String>("text")!!) }
   else -> result.notImplemented()
  }
 }

 private fun requireIdle() {
  if (ConnectionService.running) throw IllegalStateException("Сначала отключите соединение")
 }

 // -------------------------------------------------------------------------
 // Connection

 private fun connect(result: MethodChannel.Result) {
  if (ProfileStore.active(this) == null) {
   result.error("failed", "Сначала добавьте колонку", null)
   return
  }
  if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
   requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), REQUEST_NOTIFICATIONS)
  }
  if (SettingsStore.mode(this) == SettingsStore.MODE_VPN) {
   val consent = VpnService.prepare(this)
   if (consent != null) {
    @Suppress("DEPRECATION")
    startActivityForResult(consent, REQUEST_VPN)
    result.success(false)
    return
   }
  }
  launchService()
  result.success(true)
 }

 private fun launchService() {
  startForegroundService(Intent(this, ConnectionService::class.java).setAction(ConnectionService.START))
 }

 @Deprecated("Deprecated in Android")
 override fun onActivityResult(request: Int, code: Int, data: Intent?) {
  super.onActivityResult(request, code, data)
  when (request) {
   REQUEST_VPN -> if (code == RESULT_OK) launchService() else emit("toast", "Без разрешения VPN подключиться нельзя")
   REQUEST_FILE -> {
    val reply = pendingResult ?: return
    pendingResult = null
    val uri = data?.data
    if (code != RESULT_OK || uri == null) {
     reply.success(null)
     return
    }
    background(reply) { importFile(uri) }
   }
  }
 }

 /** Imports a station config (dashboard-setup.json, exit.json, …) or a cloud.json. */
 private fun importFile(uri: Uri): String {
  val bytes = contentResolver.openInputStream(uri)!!.use { stream ->
   val out = ByteArrayOutputStream()
   val buffer = ByteArray(4096)
   while (true) {
    val n = stream.read(buffer)
    if (n < 0) break
    require(out.size() + n <= 524288) { "Файл слишком большой" }
    out.write(buffer, 0, n)
   }
   out.toByteArray()
  }
  val cfg = try { JSONObject(String(bytes, Charsets.UTF_8)) } catch (_: Exception) { null }
  return if (cfg != null && !CloudSdk.isCloudOnlyJson(cfg)) {
   require(bytes.size <= 65536) { "Файл слишком большой" }
   requireIdle()
   ProfileStore.addOrUpdate(this, cfg)
   Vault.migrate(this)
   "Колонка добавлена"
  } else {
   CloudSdk.importCloud(this, bytes)
   "cloud.json импортирован"
  }
 }

 // -------------------------------------------------------------------------
 // Data for the UI

 private fun stateMap(): Map<String, Any?> = mapOf(
  "running" to ConnectionService.running,
  "connected" to ConnectionService.connected,
  "status" to ConnectionService.status,
  "since" to ConnectionService.since,
  "mode" to if (ConnectionService.running) ConnectionService.activeMode else SettingsStore.mode(this),
  "activeId" to ConnectionService.activeProfileId,
  "exitIp" to ConnectionService.exitIp,
  "geo" to ConnectionService.geo?.toMap(),
 )

 private fun profilesMap(): Map<String, Any?> {
  val active = ProfileStore.active(this)
  return mapOf(
   "active" to (active?.id ?: ""),
   "items" to ProfileStore.list(this).map {
    mapOf(
     "id" to it.id,
     "label" to it.label,
     "exitIp" to it.exitIp,
     "speaker" to it.config.optString("speaker", ""),
     "url" to it.config.optString("station_url", ""),
     "kind" to it.config.optString("station_kind", "station"),
     "geo" to Geo.remembered(this, it.id)?.toMap(),
    )
   },
  )
 }

 @Volatile private var avatarTried = false

 /**
  * The accent the system UI is painted with on Android 12+, as a seed colour
  * and a palette style (TONAL_SPOT, CONTENT, VIBRANT, …), or null where there
  * is none. In order:
  *  - ColorOS / OxygenOS: the colour picked in Personalisation (white, for
  *    instance), which its system UI uses instead of the wallpaper palette;
  *  - AOSP: the palette and style picked in Wallpaper & style;
  *  - the Monet accent of the wallpaper.
  */
 private fun systemColors(): Map<String, Any?>? {
  if (Build.VERSION.SDK_INT < 31) return null
  val oplus = readSetting { android.provider.Settings.System.getString(contentResolver, "icon_material_style_and_seed_color") }
  oplus?.split(',')?.map { it.trim() }?.let { p ->
   val seed = p.getOrNull(1)?.toIntOrNull()
   if (seed != null) return mapOf("seed" to seed, "style" to p[0], "source" to "oplus")
  }
  val aosp = readSetting { android.provider.Settings.Secure.getString(contentResolver, "theme_customization_overlay_packages") }
  if (aosp != null) {
   try {
    val j = JSONObject(aosp)
    val palette = j.optString("android.theme.customization.system_palette")
    if (palette.matches(Regex("[0-9a-fA-F]{6,8}"))) {
     return mapOf(
      "seed" to (palette.toLong(16) or 0xFF000000L).toInt(),
      "style" to j.optString("android.theme.customization.theme_style", "TONAL_SPOT"),
      "source" to "aosp",
     )
    }
   } catch (_: Exception) {
   }
  }
  return mapOf("seed" to getColor(android.R.color.system_accent1_500), "style" to "TONAL_SPOT", "source" to "monet")
 }

 /** Hidden settings may be unreadable for apps on some builds. */
 private fun readSetting(read: () -> String?): String? = try { read()?.takeIf { it.isNotBlank() } } catch (_: Exception) { null }

 private fun accountMap(): Map<String, Any?>? {
  val profile = AccountStore.load(this) ?: return null
  val avatar = AccountStore.avatarFile(this)
  return mapOf(
   "login" to profile.login,
   "displayName" to profile.displayName,
   "hasPlus" to profile.hasPlus,
   "avatar" to if (avatar.isFile) avatar.absolutePath else null,
   "avatarStamp" to if (avatar.isFile) avatar.lastModified() else 0L,
   "cloudSent" to SettingsStore.cloudSent(this),
  )
 }

 private fun settingsMap(): Map<String, Any?> = mapOf(
  "mode" to SettingsStore.mode(this),
  "socksPort" to SettingsStore.socksPort(this),
  "bypassLan" to SettingsStore.bypassLan(this),
  "perAppMode" to SettingsStore.perAppMode(this),
  "perAppPackages" to SettingsStore.perAppPackages(this).toList(),
  "keepLog" to SettingsStore.keepLogAfterDisconnect(this),
 )

 private fun setSetting(key: String, value: Any?) {
  when (key) {
   "mode" -> { requireIdle(); SettingsStore.setMode(this, value as String) }
   "socksPort" -> { requireIdle(); SettingsStore.setSocksPort(this, (value as Number).toInt()) }
   "bypassLan" -> SettingsStore.setBypassLan(this, value as Boolean)
   "perAppMode" -> SettingsStore.setPerAppMode(this, value as String)
   "perAppPackages" -> SettingsStore.setPerAppPackages(this, (value as List<*>).filterIsInstance<String>().toSet())
   "keepLog" -> SettingsStore.setKeepLogAfterDisconnect(this, value as Boolean)
   else -> throw IllegalArgumentException("Неизвестная настройка $key")
  }
 }

 /** Launchable apps except this one, with 96 px icons as PNG. */
 private fun installedApps(): List<Map<String, Any?>> {
  val pm = packageManager
  val launcher = Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER)
  @Suppress("DEPRECATION")
  return pm.queryIntentActivities(launcher, 0)
   .map { it.activityInfo.applicationInfo }
   .distinctBy { it.packageName }
   .filter { it.packageName != packageName }
   .map { info ->
    val icon = try {
     val drawable = pm.getApplicationIcon(info)
     val bitmap = Bitmap.createBitmap(96, 96, Bitmap.Config.ARGB_8888)
     drawable.setBounds(0, 0, 96, 96)
     drawable.draw(Canvas(bitmap))
     ByteArrayOutputStream().also { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }.toByteArray()
    } catch (_: Exception) {
     null
    }
    mapOf("package" to info.packageName, "label" to pm.getApplicationLabel(info).toString(), "icon" to icon)
   }
   .sortedBy { (it["label"] as String).lowercase() }
 }

 companion object {
  private const val REQUEST_NOTIFICATIONS = 201
  private const val REQUEST_VPN = 202
  private const val REQUEST_FILE = 101
 }
}
