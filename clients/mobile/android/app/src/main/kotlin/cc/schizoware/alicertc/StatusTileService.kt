package cc.schizoware.alicertc

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.graphics.drawable.Icon
import android.net.VpnService
import android.os.Build
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService

/**
 * Quick Settings tile: shows whether the tunnel is up and where it exits
 * (flag and country as the subtitle), and toggles it on tap. When Android
 * still needs the VPN consent dialog, the tap opens the app instead.
 */
class StatusTileService : TileService() {
 companion object {
  /** Asks the system to refresh the tile; harmless when it is not added. */
  fun refresh(c: Context) {
   try { requestListeningState(c, ComponentName(c, StatusTileService::class.java)) } catch (_: Exception) {}
  }
 }

 private val receiver = object : BroadcastReceiver() {
  override fun onReceive(c: Context, i: Intent) = render()
 }

 override fun onStartListening() {
  super.onStartListening()
  if (Build.VERSION.SDK_INT >= 33) {
   registerReceiver(receiver, IntentFilter(ConnectionService.UPDATE), Context.RECEIVER_NOT_EXPORTED)
  } else {
   registerReceiver(receiver, IntentFilter(ConnectionService.UPDATE))
  }
  render()
 }

 override fun onStopListening() {
  try { unregisterReceiver(receiver) } catch (_: Exception) {}
  super.onStopListening()
 }

 private fun render() {
  val tile = qsTile ?: return
  val profile = ProfileStore.active(this)
  val geo = ConnectionService.geo
  tile.label = "YaRTC"
  when {
   ConnectionService.connected -> {
    tile.state = Tile.STATE_ACTIVE
    tile.icon = Icon.createWithResource(this, R.drawable.ic_shield_on)
    tile.subtitle = geo?.place() ?: ConnectionService.exitIp.ifEmpty { "Защищено" }
   }
   ConnectionService.running -> {
    tile.state = Tile.STATE_ACTIVE
    tile.icon = Icon.createWithResource(this, R.drawable.ic_shield_off)
    tile.subtitle = "Подключение…"
   }
   profile == null -> {
    tile.state = Tile.STATE_UNAVAILABLE
    tile.icon = Icon.createWithResource(this, R.drawable.ic_shield_off)
    tile.subtitle = "Нет колонки"
   }
   else -> {
    tile.state = Tile.STATE_INACTIVE
    tile.icon = Icon.createWithResource(this, R.drawable.ic_shield_off)
    tile.subtitle = "Не защищено"
   }
  }
  tile.contentDescription = "YaRTC: ${tile.subtitle}"
  tile.updateTile()
 }

 override fun onClick() {
  super.onClick()
  if (isLocked) unlockAndRun { toggle() } else toggle()
 }

 private fun toggle() {
  if (ConnectionService.running) {
   startService(Intent(this, ConnectionService::class.java).setAction(ConnectionService.STOP))
   return
  }
  if (ProfileStore.active(this) == null ||
   (SettingsStore.mode(this) == SettingsStore.MODE_VPN && VpnService.prepare(this) != null)
  ) {
   openApp()
   return
  }
  try {
   startForegroundService(Intent(this, ConnectionService::class.java).setAction(ConnectionService.START))
  } catch (_: Exception) {
   // ForegroundServiceStartNotAllowedException and the like: let the app start it.
   openApp()
  }
 }

 private fun openApp() {
  val intent = Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
  if (Build.VERSION.SDK_INT >= 34) {
   startActivityAndCollapse(PendingIntent.getActivity(this, 2, intent, PendingIntent.FLAG_IMMUTABLE))
  } else {
   @Suppress("DEPRECATION")
   startActivityAndCollapse(intent)
  }
 }
}
