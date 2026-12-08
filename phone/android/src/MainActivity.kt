package cc.schizoware.alicertc

import android.Manifest
import android.app.Activity
import android.app.AlertDialog
import android.app.Dialog
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.content.res.ColorStateList
import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.ColorDrawable
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.RippleDrawable
import android.net.Uri
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.os.Debug
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.text.InputType
import android.text.TextUtils
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.Button
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.ImageButton
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.PopupMenu
import android.widget.ScrollView
import android.widget.TextView
import android.widget.Toast
import org.json.JSONObject
import java.io.File
import java.util.Locale
import java.util.concurrent.Executors
import com.google.zxing.BarcodeFormat
import com.google.zxing.qrcode.QRCodeWriter

class MainActivity:Activity(){
 private val bg=Color.rgb(18,18,20);private val barBg=Color.rgb(28,28,32);private val surface=Color.rgb(31,31,36);private val divider=Color.rgb(46,46,52)
 private val ink=Color.rgb(236,236,240);private val muted=Color.rgb(160,160,172);private val accent=Color.rgb(179,157,219);private val ok=Color.rgb(129,199,132);private val danger=Color.rgb(239,154,154)
 private val M=ViewGroup.LayoutParams.MATCH_PARENT;private val W=ViewGroup.LayoutParams.WRAP_CONTENT
 private lateinit var body:LinearLayout;private lateinit var page:LinearLayout
 private var state:TextView?=null;private var timer:TextView?=null;private var fab:ImageButton?=null;private var profileBar:View?=null
 private var fabMode=-1;private var menuDialog:Dialog?=null;private var loginDialog:AlertDialog?=null
 private val executor=Executors.newSingleThreadExecutor();private val handler=Handler(Looper.getMainLooper())
 @Volatile private var tab=0;private var busy=false;@Volatile private var authGeneration=0
 private val receiver=ConnectionStateReceiver(Runnable{refresh()})
 private val ticker=object:Runnable{override fun run(){refresh();handler.postDelayed(this,1000)}}

 override fun onCreate(saved:Bundle?){
  super.onCreate(saved);tab=saved?.getInt("tab")?:0;window.statusBarColor=barBg;window.navigationBarColor=bg
  try{val pending=File(filesDir,"incoming.private.json");if(pending.exists()){try{require(pending.length()<=65536);val cfg=JSONObject(pending.readText());Vault.validate(cfg);Vault.save(this,cfg)}finally{pending.delete()}};CloudSdk.consumePending(this);Vault.migrate(this)}catch(_:Exception){toast("Не удалось прочитать конфигурацию")}
  build();if(saved==null)intent?.data?.let{handlePair(it.toString())}
 }
 override fun onSaveInstanceState(outState:Bundle){super.onSaveInstanceState(outState);outState.putInt("tab",tab)}
 override fun onNewIntent(intent:Intent){super.onNewIntent(intent);setIntent(intent);intent.data?.let{handlePair(it.toString())}}
 override fun onStart(){super.onStart();if(Build.VERSION.SDK_INT>=33)registerReceiver(receiver,IntentFilter(ConnectionService.UPDATE),Context.RECEIVER_NOT_EXPORTED)else registerReceiver(receiver,IntentFilter(ConnectionService.UPDATE));handler.post(ticker)}
 override fun onStop(){handler.removeCallbacks(ticker);unregisterReceiver(receiver);menuDialog?.dismiss();menuDialog=null;super.onStop()}
 override fun onDestroy(){authGeneration++;loginDialog?.dismiss();loginDialog=null;menuDialog?.dismiss();menuDialog=null;executor.shutdown();super.onDestroy()}
 @Deprecated("Deprecated in Android")
 override fun onBackPressed(){if(tab!=0){tab=0;build()}else super.onBackPressed()}

 private fun dp(n:Int)=(resources.displayMetrics.density*n+.5f).toInt()
 private fun lp(w:Int,h:Int,weight:Float=0f)=LinearLayout.LayoutParams(w,h,weight)
 private fun rect(color:Int,radius:Int=0)=GradientDrawable().apply{setColor(color);cornerRadius=dp(radius).toFloat()}
 private fun oval(color:Int)=GradientDrawable().apply{shape=GradientDrawable.OVAL;setColor(color)}
 private fun ripple(color:Int,radius:Int=0)=RippleDrawable(ColorStateList.valueOf(0x22FFFFFF),rect(color,radius),rect(Color.WHITE,radius))
 private fun label(value:String,size:Float,color:Int=ink,medium:Boolean=false):TextView=TextView(this).apply{text=value;textSize=size;setTextColor(color);if(medium)typeface=Typeface.create("sans-serif-medium",Typeface.NORMAL)}
 private fun iconView(kind:String,tint:Int)=ImageView(this).apply{setImageDrawable(LineIcon(kind,tint));importantForAccessibility=View.IMPORTANT_FOR_ACCESSIBILITY_NO}
 private fun iconButton(kind:String,description:String,action:(View)->Unit):ImageButton=ImageButton(this).apply{setImageDrawable(LineIcon(kind,ink));setPadding(dp(12),dp(12),dp(12),dp(12));scaleType=ImageView.ScaleType.FIT_CENTER;background=ripple(Color.TRANSPARENT,24);contentDescription=description;setOnClickListener{action(it)}}
 private fun button(parent:LinearLayout,title:String,accented:Boolean=false,action:()->Unit):Button=Button(this).apply{text=title;isAllCaps=false;textSize=15f;stateListAnimator=null;setTextColor(if(accented)bg else ink);background=ripple(if(accented)accent else Color.rgb(52,52,58),8);minHeight=dp(48);minimumHeight=dp(48);setPadding(dp(16),dp(8),dp(16),dp(8));setOnClickListener{action()};parent.addView(this,lp(M,W).apply{topMargin=dp(12)})}
 private fun dialog()=AlertDialog.Builder(this,android.R.style.Theme_DeviceDefault_Dialog_Alert)
 private fun padded(v:View)=FrameLayout(this).apply{setPadding(dp(20),dp(8),dp(20),0);addView(v)}
 private fun input(value:String,hintText:String,type:Int)=EditText(this).apply{setText(value);setSelection(text.length);hint=hintText;setTextColor(ink);setHintTextColor(muted);inputType=type}
 private fun toast(s:String){Toast.makeText(this,s,Toast.LENGTH_LONG).show()}

 private fun build(){
  state=null;timer=null;fab=null;profileBar=null;fabMode=-1
  body=LinearLayout(this).apply{orientation=LinearLayout.VERTICAL;setBackgroundColor(bg)};setContentView(body)
  body.addView(appBar(),lp(M,dp(56)))
  val frame=FrameLayout(this);val scroll=ScrollView(this)
  page=LinearLayout(this).apply{orientation=LinearLayout.VERTICAL;setPadding(dp(12),dp(4),dp(12),dp(96))}
  scroll.addView(page,FrameLayout.LayoutParams(M,W));frame.addView(scroll,FrameLayout.LayoutParams(M,M));body.addView(frame,lp(M,0,1f))
  when(tab){0->profilePage();1->stationPage();else->settingsPage()}
  if(tab==0){
   val button=ImageButton(this).apply{setPadding(dp(16),dp(16),dp(16),dp(16));scaleType=ImageView.ScaleType.FIT_CENTER;elevation=dp(6).toFloat();setOnClickListener{toggleVPN()}}
   fab=button;frame.addView(button,FrameLayout.LayoutParams(dp(56),dp(56),Gravity.BOTTOM or Gravity.END).apply{setMargins(0,0,dp(16),dp(16))})
  }
  val status=LinearLayout(this).apply{orientation=LinearLayout.VERTICAL;setBackgroundColor(barBg);setPadding(dp(16),dp(10),dp(16),dp(10));minimumHeight=dp(56);gravity=Gravity.CENTER_VERTICAL;background=ripple(barBg);setOnClickListener{showLog()}}
  state=label("",14f,ink,true).apply{maxLines=2;ellipsize=TextUtils.TruncateAt.END}
  timer=label("",12f,muted).apply{setSingleLine();ellipsize=TextUtils.TruncateAt.END;setPadding(0,dp(2),0,0)}
  status.addView(state,lp(M,W));status.addView(timer,lp(M,W));body.addView(status,lp(M,W));refresh()
 }
 private fun appBar():View{
  val bar=LinearLayout(this).apply{orientation=LinearLayout.HORIZONTAL;gravity=Gravity.CENTER_VERTICAL;setBackgroundColor(barBg);elevation=dp(4).toFloat();setPadding(dp(4),0,dp(4),0)}
  bar.addView(iconButton("menu","Меню"){showMenu()},lp(dp(48),dp(48)))
  val title=label(when(tab){0->"YARTC";1->"Аккаунт и колонка";else->"Настройки"},20f,ink,true).apply{setSingleLine();ellipsize=TextUtils.TruncateAt.END;setPadding(dp(8),0,dp(8),0)}
  bar.addView(title,lp(0,W,1f))
  if(tab==0)bar.addView(iconButton("add","Добавить профиль"){showAdd()},lp(dp(48),dp(48)))
  bar.addView(iconButton("more","Ещё"){showOverflow(it)},lp(dp(48),dp(48)))
  return bar
 }
 private fun showOverflow(anchor:View){
  val popup=PopupMenu(this,anchor)
  popup.menu.add(0,1,0,"Журнал соединения");popup.menu.add(0,2,1,"Аккаунт и колонка");popup.menu.add(0,3,2,"Настройки")
  popup.setOnMenuItemClickListener{item->when(item.itemId){1->showLog();2->{tab=1;build()};else->{tab=2;build()}};true}
  popup.show()
 }
 private fun showMenu(){
  menuDialog?.dismiss()
  val dialog=Dialog(this,android.R.style.Theme_DeviceDefault_Dialog_NoActionBar)
  val overlay=FrameLayout(this).apply{setOnClickListener{dialog.dismiss()}}
  val drawer=LinearLayout(this).apply{orientation=LinearLayout.VERTICAL;setPadding(dp(12),dp(28),dp(12),dp(16));setBackgroundColor(Color.rgb(26,26,30));isClickable=true}
  overlay.addView(drawer,FrameLayout.LayoutParams(minOf(dp(300),(resources.displayMetrics.widthPixels*.84f).toInt()),M,Gravity.START))
  drawer.addView(label("YARTC",26f,ink,true).apply{setPadding(dp(12),0,dp(12),0)},lp(M,W))
  drawer.addView(label("VPN через вашу колонку",13f,muted).apply{setPadding(dp(12),dp(2),dp(12),dp(20))},lp(M,W))
  val labels=arrayOf("Профили","Аккаунт и колонка","Настройки","Журнал соединения");val icons=arrayOf("server","account","settings","log")
  labels.forEachIndexed{i,name->
   val selected=i==tab;val tint=if(selected)accent else muted
   val row=LinearLayout(this).apply{orientation=LinearLayout.HORIZONTAL;gravity=Gravity.CENTER_VERTICAL;setPadding(dp(12),0,dp(12),0);background=ripple(if(selected)Color.rgb(54,45,69) else Color.TRANSPARENT,24);setOnClickListener{dialog.dismiss();if(i==3)showLog()else{tab=i;build()}}}
   row.addView(iconView(icons[i],tint),lp(dp(24),dp(24)))
   row.addView(label(name,15f,if(selected)accent else ink,selected).apply{setPadding(dp(20),0,0,0)},lp(0,W,1f))
   drawer.addView(row,lp(M,dp(48)).apply{topMargin=dp(4)})
  }
  dialog.setContentView(overlay)
  dialog.window?.apply{setBackgroundDrawable(ColorDrawable(0x99000000.toInt()));setLayout(M,M)}
  menuDialog=dialog;dialog.show()
 }

 private fun section(title:String){page.addView(label(title.uppercase(),12f,accent,true).apply{letterSpacing=.08f;setPadding(dp(4),dp(16),0,dp(8))},lp(M,W))}
 private fun card():LinearLayout=LinearLayout(this).apply{orientation=LinearLayout.VERTICAL;background=rect(surface,8);page.addView(this,lp(M,W))}
 private fun row(parent:LinearLayout,kind:String,title:String,sub:String?,tint:Int=muted,titleColor:Int=ink,action:(()->Unit)?=null){
  if(parent.childCount>0)parent.addView(View(this).apply{setBackgroundColor(divider)},lp(M,1).apply{marginStart=dp(56)})
  val r=LinearLayout(this).apply{orientation=LinearLayout.HORIZONTAL;gravity=Gravity.CENTER_VERTICAL;minimumHeight=dp(56);setPadding(dp(16),dp(8),dp(16),dp(8))}
  if(action!=null){r.background=ripple(Color.TRANSPARENT,8);r.setOnClickListener{action()}}
  r.addView(iconView(kind,tint),lp(dp(24),dp(24)))
  val texts=LinearLayout(this).apply{orientation=LinearLayout.VERTICAL;setPadding(dp(16),0,0,0)}
  texts.addView(label(title,15f,titleColor),lp(M,W))
  if(sub!=null)texts.addView(label(sub,12f,muted).apply{setLineSpacing(0f,1.1f);setPadding(0,dp(2),0,0)},lp(M,W))
  r.addView(texts,lp(0,W,1f));parent.addView(r,lp(M,W))
 }

 private fun profilePage(){
  if(!Vault.exists(this)){
   val empty=LinearLayout(this).apply{orientation=LinearLayout.VERTICAL;gravity=Gravity.CENTER_HORIZONTAL;setPadding(dp(16),dp(56),dp(16),0)}
   empty.addView(iconView("server",muted),lp(dp(48),dp(48)))
   empty.addView(label("Нет профилей",18f,ink,true).apply{gravity=Gravity.CENTER;setPadding(0,dp(16),0,dp(6))},lp(M,W))
   empty.addView(label("Добавьте колонку по ссылке из панели или импортируйте файл конфигурации.",14f,muted).apply{gravity=Gravity.CENTER},lp(M,W))
   button(empty,"Добавить профиль",true){showAdd()};page.addView(empty,lp(M,W));return
  }
  val cfg=try{Vault.load(this)}catch(_:Exception){JSONObject()}
  val name=cfg.optString("station_label","Мини 3")
  val host=(try{Uri.parse(cfg.optString("station_url")).host}catch(_:Exception){null})?:"Колонка"
  val item=LinearLayout(this).apply{orientation=LinearLayout.HORIZONTAL;gravity=Gravity.CENTER_VERTICAL;minimumHeight=dp(64);background=ripple(surface,8);setOnClickListener{profileMenu()}}
  val bar=View(this).apply{background=rect(divider,2)};profileBar=bar
  item.addView(bar,lp(dp(4),M).apply{setMargins(dp(10),dp(12),0,dp(12))})
  val texts=LinearLayout(this).apply{orientation=LinearLayout.VERTICAL;setPadding(dp(14),dp(8),dp(4),dp(8))}
  texts.addView(label(name,16f,ink,true).apply{setSingleLine();ellipsize=TextUtils.TruncateAt.END},lp(M,W))
  texts.addView(label("$host · IPv4",12f,muted).apply{setSingleLine();ellipsize=TextUtils.TruncateAt.END;setPadding(0,dp(2),0,0)},lp(M,W))
  item.addView(texts,lp(0,W,1f))
  item.addView(iconButton("more","Действия с профилем"){profileMenu()}.apply{setImageDrawable(LineIcon("more",muted))},lp(dp(48),dp(48)).apply{marginEnd=dp(4)})
  page.addView(item,lp(M,W).apply{topMargin=dp(8)})
 }
 private fun profileMenu(){
  dialog().setTitle("Профиль").setItems(arrayOf("Переименовать","Открыть панель","Привязать заново")){_,i->
   when(i){
    0->{val cfg=try{Vault.load(this)}catch(_:Exception){toast("Профиль недоступен");return@setItems}
     val field=input(cfg.optString("station_label","Мини 3"),"Имя профиля",InputType.TYPE_CLASS_TEXT)
     dialog().setTitle("Имя профиля").setView(padded(field)).setPositiveButton("Сохранить"){_,_->try{cfg.put("station_label",field.text.toString().trim().take(80));Vault.save(this,cfg);build()}catch(_:Exception){toast("Не удалось сохранить имя")}}.setNegativeButton("Отмена",null).show()}
    1->openPanel()
    else->pasteLink()
   }
  }.show()
 }
 private fun openPanel(){try{val url=Vault.load(this).optString("station_url");if(url.isEmpty())toast("Адрес панели появится после новой привязки")else startActivity(Intent(Intent.ACTION_VIEW,Uri.parse(url)))}catch(_:Exception){toast("Панель недоступна")}}
 private fun showAdd(){
  dialog().setTitle("Добавить профиль").setItems(arrayOf("Ссылка из панели","Импорт файла")){_,i->
   if(ConnectionService.running)toast("Сначала отключите VPN")else if(i==0)pasteLink()else pickFile()
  }.show()
 }
 private fun pickFile(){startActivityForResult(Intent(Intent.ACTION_OPEN_DOCUMENT).apply{type="*/*";addCategory(Intent.CATEGORY_OPENABLE)},101)}
 private fun pasteLink(){
  val field=input("","yartc://pair?…",InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_URI or InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS)
  dialog().setTitle("Ссылка из панели").setView(padded(field)).setPositiveButton("Продолжить"){_,_->handlePair(field.text.toString().trim())}.setNegativeButton("Отмена",null).show()
 }
 private fun showLog(){
  val log=ConnectionService.logText().ifBlank{"Нет событий"}
  val d=dialog().setTitle("Журнал соединения").setMessage(log).setPositiveButton("Закрыть",null).setNeutralButton("Копировать"){_,_->(getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager).setPrimaryClip(ClipData.newPlainText("YARTC",log));toast("Журнал скопирован")}.show()
  d.findViewById<TextView>(android.R.id.message)?.setTextIsSelectable(true)
 }

 private fun stationName():String=try{Vault.load(this).optString("station_label","Мини 3")}catch(_:Exception){"Мини 3"}
 private fun stationPage(){
  val logged=Vault.exists(this,"account");val configured=Vault.exists(this);val draft=Vault.exists(this,"pair_draft")
  section("Яндекс ID")
  val account=card()
  row(account,if(logged)"check" else "qr",if(logged)"Вы вошли в Яндекс" else "Войти по QR-коду",if(logged)"Нажмите, чтобы войти другим аккаунтом" else "Используйте аккаунт владельца колонки. Пароль вводится только на стороне Яндекса.",if(logged)ok else accent){startLogin()}
  section("Колонка")
  val station=card()
  row(station,"server",if(configured)stationName() else "Колонка не добавлена",if(configured)"Профиль сохранён на телефоне" else "В панели колонки нажмите «Создать код подключения».",if(configured)ok else muted)
  row(station,"link","Вставить ссылку подключения","Откройте QR камерой телефона или вставьте ссылку из панели",accent){pasteLink()}
  if(draft)row(station,"check",if(logged)"Завершить привязку" else "Войти для привязки","Адрес колонки подтверждён",accent){if(logged)finishPair()else startLogin()}
  if(configured)row(station,"open","Открыть панель колонки",null,accent){openPanel()}
 }
 private fun settingsPage(){
  section("Соединение")
  val connection=card()
  row(connection,"settings","Режим VPN","Системный VPN. IPv6 блокируется: на этой Мини 3 нет IPv6-выхода.")
  row(connection,"info","Память интерфейса","${Debug.getPss()/1024} МБ PSS. Фоновая служба работает только во время подключения.")
  row(connection,"log","Журнал соединения",ConnectionService.status,accent){showLog()}
  section("Данные")
  val data=card()
  row(data,"add","Импортировать файл конфигурации",null,accent){if(ConnectionService.running)toast("Сначала отключите VPN")else pickFile()}
  row(data,"open","Экспорт cloud.json (ADB)","Подготовить cloud.json для выгрузки по ADB",accent){work{val f=CloudSdk.exportForAdb(this);"cloud.json готов: "+f.name}}
  row(data,"trash","Удалить аккаунт и привязку","Ключи и сессия будут удалены с телефона",danger,danger){
   dialog().setTitle("Удалить данные с телефона?").setMessage("Ключи и сессия будут удалены. Настройки колонки сохранятся.").setPositiveButton("Удалить"){_,_->if(ConnectionService.running)toast("Сначала отключите VPN") else {arrayOf("session","account","pair_draft","cloud").forEach{Vault.delete(this,it)};File(filesDir,"cloud.json").delete();getExternalFilesDir(null)?.let{File(it,"cloud.json").delete()};build()}}.setNegativeButton("Отмена",null).show()
  }
  section("О приложении")
  val about=card()
  row(about,"info","YARTC 0.4.4",null)
 }

 private fun refresh(){
  val running=ConnectionService.running;val connected=ConnectionService.connected
  if(state?.text?.toString()!=ConnectionService.status)state?.text=ConnectionService.status;state?.setTextColor(if(connected)ok else ink)
  (profileBar?.background as? GradientDrawable)?.setColor(if(connected)ok else if(running)accent else divider)
  fab?.let{f->
   val mode=if(running)1 else 0
   if(mode!=fabMode){fabMode=mode;f.setImageDrawable(LineIcon(if(running)"stop" else "play",if(running)Color.WHITE else bg));f.background=RippleDrawable(ColorStateList.valueOf(0x33FFFFFF),oval(if(running)Color.rgb(211,47,47) else accent),oval(Color.WHITE));f.contentDescription=if(running)"Отключить VPN" else "Подключить VPN"}
   val enabled=!busy&&(running||Vault.exists(this));f.isEnabled=enabled;f.alpha=if(enabled)1f else .5f
  }
  val secs=if(ConnectionService.since>0)(SystemClock.elapsedRealtime()-ConnectionService.since)/1000 else 0L
  val clock=if(secs>=3600)String.format(Locale.ROOT,"%d:%02d:%02d",secs/3600,secs%3600/60,secs%60) else String.format(Locale.ROOT,"%02d:%02d",secs/60,secs%60)
  timer?.text=if(connected)"$clock · журнал по нажатию" else if(running)"Подготовка соединения" else "Не подключено · журнал по нажатию"
 }

 private fun toggleVPN(){if(ConnectionService.running)startService(Intent(this,ConnectionService::class.java).setAction(ConnectionService.STOP))else connectVPN()}
 private fun connectVPN(){if(Build.VERSION.SDK_INT>=33&&checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS)!=PackageManager.PERMISSION_GRANTED)requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS),201);val consent=VpnService.prepare(this);if(consent!=null)startActivityForResult(consent,202)else launchVPN()}
 private fun launchVPN(){startForegroundService(Intent(this,ConnectionService::class.java).setAction(ConnectionService.START))}
 private fun work(action:()->String){if(busy)return;busy=true;refresh();executor.execute{val result=try{action()}catch(e:Exception){e.message?.take(160)?:"Не удалось выполнить действие"};runOnUiThread{if(isDestroyed)return@runOnUiThread;busy=false;build();toast(result)}}}
 private fun handlePair(link:String){
  if(ConnectionService.running){toast("Отключите VPN перед сменой привязки");return}
  val pin=try{Uri.parse(link).getQueryParameter("pin")?:error("no pin")}catch(_:Exception){toast("Нужна ссылка из панели колонки");return}
  dialog().setTitle("Доверять этой колонке?").setMessage("Сверьте отпечаток с панелью колонки:\n\n"+pin.chunked(8).joinToString(" ")).setPositiveButton("Привязать"){_,_->work{val draft=Pairing.prepare(this,link);Vault.save(this,draft,"pair_draft");tab=1;"Адрес подтверждён. Войдите в Яндекс и завершите привязку."}}.setNegativeButton("Отмена",null).show()
 }
 private fun finishPair(){if(ConnectionService.running){toast("Сначала отключите VPN");return};work{"Привязана колонка: "+Pairing.finish(this)}}
 private fun startLogin(){
  if(ConnectionService.running){toast("Сначала отключите VPN");return};if(!Vault.exists(this,"pair_draft")){toast("Сначала вставьте ссылку из панели колонки: она подготовит настройки входа");return};if(busy)return
  busy=true;refresh();val generation=++authGeneration;val login=YandexLogin(this)
  executor.execute{try{val link=login.start();runOnUiThread{if(generation!=authGeneration||isDestroyed)return@runOnUiThread;showLoginQR(link){authGeneration++;busy=false;refresh()}}
   var done=false;for(attempt in 0 until 100){if(generation!=authGeneration)return@execute;Thread.sleep(2500);if(login.poll()){done=true;break}}
   if(!done)runOnUiThread{if(generation==authGeneration&&!isDestroyed){authGeneration++;busy=false;loginDialog?.dismiss();loginDialog=null;build();toast("Время ожидания входа истекло. Получите новый QR-код.")}}
   if(done)runOnUiThread{if(generation==authGeneration&&!isDestroyed){authGeneration++;busy=false;loginDialog?.dismiss();loginDialog=null;tab=1;build();toast("Вход подтверждён. Завершите привязку колонки.")}}
  }catch(e:Exception){runOnUiThread{if(generation==authGeneration&&!isDestroyed){busy=false;authGeneration++;loginDialog?.dismiss();loginDialog=null;toast(e.message?:"Ошибка входа");build()}}}}
 }
 private fun showLoginQR(link:String,cancel:()->Unit){
  val layout=LinearLayout(this).apply{orientation=LinearLayout.VERTICAL;setPadding(dp(20),dp(8),dp(20),dp(8))}
  layout.addView(label("Подтвердите вход аккаунтом владельца в Яндексе",14f,ink),lp(M,W))
  val size=512;val bits=QRCodeWriter().encode(link,BarcodeFormat.QR_CODE,size,size);val pixels=IntArray(size*size){if(bits[it%size,it/size])Color.BLACK else Color.WHITE}
  val bitmap=Bitmap.createBitmap(pixels,size,size,Bitmap.Config.ARGB_8888)
  layout.addView(ImageView(this).apply{setImageBitmap(bitmap);scaleType=ImageView.ScaleType.FIT_CENTER;contentDescription="QR-код для входа в Яндекс"},lp(M,dp(240)).apply{topMargin=dp(12)})
  button(layout,"Открыть подтверждение на телефоне",true){val u=Uri.parse(link);val h=u.host?.lowercase();if(u.scheme=="https"&&(h=="yandex.ru"||h?.endsWith(".yandex.ru")==true||h=="yandex.com"||h?.endsWith(".yandex.com")==true))startActivity(Intent(Intent.ACTION_VIEW,u))}
  loginDialog=dialog().setTitle("Вход в Яндекс").setView(layout).setNegativeButton("Отмена"){_,_->cancel()}.setOnCancelListener{cancel()}.create();loginDialog?.show()
 }
 @Deprecated("Deprecated in Android")
 override fun onActivityResult(request:Int,result:Int,data:Intent?){super.onActivityResult(request,result,data);if(request==202){if(result==RESULT_OK)launchVPN();return};if(request==101&&result==RESULT_OK){val uri=data?.data?:return;work{val bytes=contentResolver.openInputStream(uri)!!.use{stream->val out=java.io.ByteArrayOutputStream();val buffer=ByteArray(4096);while(true){val n=stream.read(buffer);if(n<0)break;require(out.size()+n<=524288);out.write(buffer,0,n)};out.toByteArray()};val cfg=try{JSONObject(String(bytes,Charsets.UTF_8))}catch(_:Exception){null};if(cfg!=null&&!CloudSdk.isCloudOnlyJson(cfg)){require(bytes.size<=65536);Vault.validate(cfg);Vault.save(this,cfg);Vault.migrate(this);"Конфигурация импортирована"}else{CloudSdk.importCloud(this,bytes);"cloud.json импортирован"}}}}
}
