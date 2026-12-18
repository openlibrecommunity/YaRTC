package cc.schizoware.alicertc

import android.app.Notification
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.graphics.drawable.Icon
import android.os.SystemClock
import android.view.View
import android.widget.RemoteViews

/**
 * The ongoing shade card, in the manner of Mullvad's: a coloured status line
 * (secured / connecting / unsecured), the exit country and city with its flag,
 * the exit IP with its network, and a Disconnect action. Colours are Material 3
 * tones with night variants; the system decoration draws the header and actions.
 */
object StatusNotification {
 enum class Phase { CONNECTING, SECURED, RECONNECTING }

 data class Snapshot(
  val phase: Phase,
  val status: String,
  val station: String,
  val proxy: Boolean,
  val socksPort: Int,
  val since: Long,
  val geo: Geo?,
 )

 fun build(c: Context, channel: String, s: Snapshot): Notification {
  val open = PendingIntent.getActivity(
   c, 0, Intent(c, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
   PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
  )
  val stop = PendingIntent.getService(
   c, 1, Intent(c, ConnectionService::class.java).setAction(ConnectionService.STOP),
   PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
  )
  val color = c.getColor(
   when (s.phase) {
    Phase.SECURED -> R.color.status_secured
    Phase.CONNECTING -> R.color.status_connecting
    Phase.RECONNECTING -> R.color.status_unsecured
   }
  )
  val label = when (s.phase) {
   Phase.SECURED -> if (s.proxy) "Прокси активен" else "Соединение защищено"
   Phase.CONNECTING -> "Подключение"
   Phase.RECONNECTING -> "Соединение не защищено"
  }
  val location = when {
   s.phase == Phase.SECURED && s.geo != null -> s.geo.place()
   s.phase == Phase.SECURED -> "Определяю местоположение…"
   else -> s.status
  }
  val address = s.geo?.let { g -> listOf(g.ip, g.org).filter { it.isNotBlank() }.joinToString(" · ") }.orEmpty()
  val details = listOf(s.station, if (s.proxy) "SOCKS5 127.0.0.1:${s.socksPort}" else "VPN").joinToString(" · ")

  fun RemoteViews.fill(): RemoteViews {
   setInt(R.id.status_dot, "setColorFilter", color)
   setTextViewText(R.id.status_label, label)
   setTextColor(R.id.status_label, color)
   setTextViewText(R.id.location, location)
   return this
  }
  val small = RemoteViews(c.packageName, R.layout.notification_status).fill()
  val big = RemoteViews(c.packageName, R.layout.notification_status_big).fill().apply {
   setTextViewText(R.id.address, if (s.phase == Phase.SECURED) address else "")
   setViewVisibility(R.id.address, if (s.phase == Phase.SECURED && address.isNotEmpty()) View.VISIBLE else View.GONE)
   setTextViewText(R.id.details, details)
   if (s.phase == Phase.SECURED && s.since > 0) {
    val base = SystemClock.elapsedRealtime() - (System.currentTimeMillis() - s.since).coerceAtLeast(0)
    setChronometer(R.id.uptime, base, null, true)
    setViewVisibility(R.id.uptime, View.VISIBLE)
   } else {
    setChronometer(R.id.uptime, SystemClock.elapsedRealtime(), null, false)
    setViewVisibility(R.id.uptime, View.GONE)
   }
  }

  return Notification.Builder(c, channel)
   .setSmallIcon(if (s.phase == Phase.SECURED) R.drawable.ic_shield_on else R.drawable.ic_shield_off)
   .setColor(color)
   // Plain text for the lock screen, watches and accessibility.
   .setContentTitle(label)
   .setContentText(listOf(location, address).filter { it.isNotBlank() }.joinToString(" · "))
   .setSubText(s.station)
   .setStyle(Notification.DecoratedCustomViewStyle())
   .setCustomContentView(small)
   .setCustomBigContentView(big)
   .setContentIntent(open)
   .setOngoing(true)
   .setOnlyAlertOnce(true)
   .setShowWhen(false)
   .setCategory(Notification.CATEGORY_SERVICE)
   .setVisibility(Notification.VISIBILITY_PUBLIC)
   .setForegroundServiceBehavior(Notification.FOREGROUND_SERVICE_IMMEDIATE)
   .addAction(Notification.Action.Builder(Icon.createWithResource(c, R.drawable.ic_power), "Отключить", stop).build())
   .build()
 }
}
