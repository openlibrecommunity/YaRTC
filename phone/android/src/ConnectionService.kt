package cc.schizoware.alicertc

import java.lang.Process
import android.app.*
import android.content.*
import android.net.*
import android.os.*
import org.json.JSONObject
import java.io.*
import java.util.UUID
import java.util.concurrent.*

class ConnectionService:VpnService(){
 companion object {
  const val START="cc.schizoware.alicertc.CONNECT";const val STOP="cc.schizoware.alicertc.STOP";const val UPDATE="cc.schizoware.alicertc.STATE"
  @Volatile var running=false;@Volatile var connected=false;@Volatile var status="Отключено";@Volatile var since=0L
  private val history=java.util.ArrayDeque<String>()
  @Synchronized fun logText()=history.joinToString("\n")
  @Synchronized private fun remember(s:String){if(history.size>=12)history.removeFirst();history.addLast(s)}
 }
 private val channel="alice-call-connection";private val notice=73
 @Volatile private var wanted=false;@Volatile private var core:Process?=null;@Volatile private var tunnel:Process?=null
 private var descriptor:ParcelFileDescriptor?=null;private var fdServer:LocalServerSocket?=null
 private lateinit var wake:PowerManager.WakeLock
 override fun onCreate(){super.onCreate();val nm=getSystemService(NOTIFICATION_SERVICE) as NotificationManager;nm.createNotificationChannel(NotificationChannel(channel,"VPN через Мини 3",NotificationManager.IMPORTANCE_LOW));wake=(getSystemService(POWER_SERVICE) as PowerManager).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK,"$packageName:call").apply{setReferenceCounted(false)}}
 private fun notification(text:String):Notification{
  val open=PendingIntent.getActivity(this,0,Intent(this,MainActivity::class.java),PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
  val stop=PendingIntent.getService(this,1,Intent(this,ConnectionService::class.java).setAction(STOP),PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
  return Notification.Builder(this,channel).setSmallIcon(android.R.drawable.stat_sys_upload_done).setContentTitle("YARTC").setContentText(text).setContentIntent(open).setOngoing(true).addAction(Notification.Action.Builder(android.graphics.drawable.Icon.createWithResource(this,android.R.drawable.ic_menu_close_clear_cancel),"Отключить",stop).build()).build()
 }
 private fun state(text:String,ready:Boolean=false){status=text;connected=ready;if(ready&&since==0L)since=SystemClock.elapsedRealtime();remember(text);(getSystemService(NOTIFICATION_SERVICE) as NotificationManager).notify(notice,notification(text));sendBroadcast(Intent(UPDATE).setPackage(packageName))}
 private fun terminate(p:Process?){p?:return;p.destroy();Thread{try{if(!p.waitFor(8,TimeUnit.SECONDS))p.destroyForcibly()}catch(_:InterruptedException){Thread.currentThread().interrupt()}}.start()}
 override fun onStartCommand(intent:Intent?,flags:Int,startId:Int):Int{
  if(intent?.action==STOP){wanted=false;status="Отключение…";sendBroadcast(Intent(UPDATE).setPackage(packageName));terminate(core);if(core==null)stopSelf();return START_NOT_STICKY}
  if(prepare(this)!=null){stopSelf();return START_NOT_STICKY};if(wanted||running)return START_NOT_STICKY
  wanted=true;running=true;since=0;File(filesDir,"core-status.private.log").writeText("");startForeground(notice,notification("Подключение…"));Thread({connectLoop()},"yartc-core").start();return START_NOT_STICKY
 }
 private fun connectLoop(){
  val plain=File(filesDir,"active-call.private.json");var failed=false
  try{
   state("Создаю защищённый канал…")
   val cfg=Vault.load(this);Vault.validate(cfg);cfg.put("listen","127.0.0.1:1088");cfg.put("replay_file",File(filesDir,"accepted-calls.private.json").absolutePath)
   val process=startTunnel(cfg,plain);core=process;if(!wanted)process.destroy()
   wake.acquire(6*3600000L)
   process.inputStream.bufferedReader().use{reader->FileOutputStream(File(filesDir,"core-status.private.log"),true).use{log->
    reader.lineSequence().forEach{line->
     if(log.channel.size()<16384){log.write((line+"\n").toByteArray());log.flush()}
     if(line=="SIP_REGISTERED"){plain.delete();wake.acquire(6*3600000L)}
     if(wanted)when{
      line=="SIP_REGISTERED"->state("Сессия зарегистрирована…")
      line=="OWN_CALL_ROUTE_READY"->state("Соединяюсь с колонкой…")
      line=="OWN_CALL_ESTABLISHED"->state("Проверяю защищённый канал…")
      line.startsWith("SOCKS_PROXY_READY ")->state("VPN подключён",true)
      line=="CALL_RECONNECTING"||line=="CALL_CLOSED"->{since=0;state("Переподключение…")}
     }
    }
   }}
   process.waitFor();core=null

  }catch(_:Exception){failed=wanted;if(failed)state("Не удалось подключиться. Проверьте сеть и сессию.");wanted=false}
  finally{closeTunnel();plain.delete();terminate(core);core=null;running=false;connected=false;since=0;if(wake.isHeld)wake.release();if(!failed)status="Отключено";sendBroadcast(Intent(UPDATE).setPackage(packageName));stopForeground(STOP_FOREGROUND_REMOVE);stopSelf()}
 }
 private fun startTunnel(cfg:JSONObject,plain:File):Process{
  val timer=Executors.newSingleThreadScheduledExecutor();val deadline=timer.schedule({tunnel?.destroy();try{fdServer?.close()}catch(_:IOException){}},20,TimeUnit.SECONDS)
  try{
   // leave ipv6 blocked: the station has no ipv6 exit
   descriptor=Builder().setSession("YARTC").setMtu(1400).addAddress("10.77.0.2",32).addRoute("0.0.0.0",0).addDnsServer("1.1.1.1").addDisallowedApplication(packageName).setBlocking(false).apply{if(Build.VERSION.SDK_INT>=29)setMetered(false)}.establish()?:throw IOException("VPN permission")
   val name="alice-tun-"+UUID.randomUUID();val server=LocalServerSocket(name);fdServer=server
   val command=ProcessBuilder(applicationInfo.nativeLibraryDir+"/libyartc.so","vpn",name,"--role","caller","--config",plain.absolutePath,"--seconds","3600").directory(filesDir).redirectErrorStream(true)
   cfg.put("ca_file",NativeEnvironment.configure(this,command,"64MiB").absolutePath);plain.writeText(cfg.toString(),Charsets.UTF_8)
   val process=command.start();tunnel=process
   try{server.accept().use{socket->require(socket.peerCredentials.uid==android.os.Process.myUid());socket.setFileDescriptorsForSend(arrayOf(descriptor!!.fileDescriptor));socket.outputStream.write(1);socket.outputStream.flush()}}finally{server.close();fdServer=null}
   return process
  }finally{deadline.cancel(false);timer.shutdownNow()}
 }
 @Synchronized private fun closeTunnel(){terminate(tunnel);tunnel=null;try{fdServer?.close()}catch(_:IOException){};fdServer=null;try{descriptor?.close()}catch(_:IOException){};descriptor=null}
 override fun onRevoke(){wanted=false;terminate(core);closeTunnel();stopSelf()}
 override fun onDestroy(){wanted=false;closeTunnel();terminate(core);if(wake.isHeld)wake.release();running=false;connected=false;super.onDestroy()}
 override fun onBind(intent:Intent):IBinder?=super.onBind(intent)
}
class ConnectionStateReceiver(private val callback:Runnable):BroadcastReceiver(){override fun onReceive(c:Context,i:Intent){callback.run()}}
