package cc.schizoware.alicertc

import android.content.Context
import android.net.Uri
import org.json.JSONObject
import java.net.*
import java.security.MessageDigest
import java.security.cert.X509Certificate
import javax.net.ssl.*

object Http {
 fun request(url:String,body:ByteArray?=null,type:String="application/json",headers:Map<String,String> = emptyMap(),cookies:CookieManager?=null,pin:String?=null,redirects:Int=0):ByteArray{
  val uri=URI(url);require(uri.scheme=="https")
  val c=URL(url).openConnection() as HttpsURLConnection
  if(pin!=null){require(pin.matches(Regex("[a-fA-F0-9]{64}")));val trust=object:X509TrustManager{
   override fun getAcceptedIssuers()=emptyArray<X509Certificate>()
   override fun checkClientTrusted(chain:Array<X509Certificate>,auth:String){throw java.security.cert.CertificateException("client certificate")}
   override fun checkServerTrusted(chain:Array<X509Certificate>,auth:String){require(chain.isNotEmpty());chain[0].checkValidity();val got=MessageDigest.getInstance("SHA-256").digest(chain[0].encoded).joinToString(""){"%02x".format(it)};if(!got.equals(pin,true))throw java.security.cert.CertificateException("Station fingerprint mismatch")}
  };c.sslSocketFactory=SSLContext.getInstance("TLS").apply{init(null,arrayOf(trust),null)}.socketFactory;c.hostnameVerifier=HostnameVerifier{_,session->val got=MessageDigest.getInstance("SHA-256").digest(session.peerCertificates[0].encoded).joinToString(""){"%02x".format(it)};got.equals(pin,true)}}
  c.connectTimeout=15000;c.readTimeout=20000;c.instanceFollowRedirects=false;c.setRequestProperty("User-Agent","Mozilla/5.0 (Linux; Android 16) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Mobile Safari/537.36")
  cookies?.get(uri,emptyMap())?.forEach{(k,v)->c.setRequestProperty(k,v.joinToString("; "))};headers.forEach{(k,v)->c.setRequestProperty(k,v)}
  try{if(body!=null){c.requestMethod="POST";c.doOutput=true;c.setRequestProperty("Content-Type",type);c.outputStream.use{it.write(body)}};cookies?.put(uri,c.headerFields.filterKeys{it!=null});val redirect=c.getHeaderField("Location");if(c.responseCode in listOf(301,302,303,307,308)&&redirect!=null&&pin==null&&uri.host=="passport.yandex.ru"){require(redirects<4);val next=uri.resolve(redirect);require(next.scheme=="https"&&next.host==uri.host);return request(next.toString(),if(c.responseCode in listOf(307,308))body else null,type,headers,cookies,null,redirects+1)};val ok=c.responseCode in 200..299;val input=if(ok)c.inputStream else c.errorStream;val data=input?.use{stream->val out=java.io.ByteArrayOutputStream();val b=ByteArray(4096);while(true){val n=stream.read(b);if(n<0)break;require(out.size()+n<=1048576);out.write(b,0,n)};out.toByteArray()}?:byteArrayOf();if(!ok){val message=try{JSONObject(String(data)).optString("error","HTTP ${c.responseCode}")}catch(_:Exception){"HTTP ${c.responseCode}"};throw java.io.IOException(message.take(160))};return data}finally{c.disconnect()}
 }
 fun form(values:Map<String,String>)=values.entries.joinToString("&"){URLEncoder.encode(it.key,"UTF-8")+"="+URLEncoder.encode(it.value,"UTF-8")}.toByteArray()
 fun json(url:String,j:JSONObject,headers:Map<String,String> = emptyMap(),cookies:CookieManager?=null,pin:String?=null)=JSONObject(String(request(url,j.toString().toByteArray(),headers=headers,cookies=cookies,pin=pin),Charsets.UTF_8))
}

class YandexLogin(private val c:Context){
 private val cookies=CookieManager(null,CookiePolicy.ACCEPT_ORIGINAL_SERVER);private var csrf="";private var submit=JSONObject();private var started=0L
 fun start():String{
  val page=String(Http.request("https://passport.yandex.ru/pwl-yandex",cookies=cookies));csrf=Regex("__CSRF__ = \\\"([^\\\"]+)").find(page)?.groupValues?.get(1)?:throw java.io.IOException("Яндекс изменил страницу входа")
  val headers=mapOf("X-CSRF-Token" to csrf)
  submit=Http.json("https://passport.yandex.ru/pwl-yandex/api/passport/auth/password/submit",JSONObject().put("retpath","https://passport.yandex.ru/"),headers,cookies)
  val magic=JSONObject(String(Http.request("https://passport.yandex.ru/pwl-yandex/api/passport/auth/magic/code",Http.form(mapOf("location_id" to "0","magic_track_id" to submit.getString("track_id"),"track_id" to "")),"application/x-www-form-urlencoded",headers,cookies)))
  started=System.currentTimeMillis();return magic.getString("link")
 }
 fun poll():Boolean{
  require(System.currentTimeMillis()-started<300000){"QR-код истёк"};val headers=mapOf("X-CSRF-Token" to csrf)
  val state=Http.json("https://passport.yandex.ru/pwl-yandex/api/passport/auth/magic/code/status",submit,headers,cookies)
  if(state.optString("state")!="otp_auth_finished")return false
  Http.request("https://passport.yandex.ru/pwl-yandex/api/passport/sessions/get_session",Http.form(mapOf("track_id" to state.getString("trackId"))),"application/x-www-form-urlencoded",headers,cookies)
  val all=cookies.cookieStore.cookies.filter{it.domain?.endsWith("yandex.ru")==true}.joinToString("; "){it.name+"="+it.value}
  val xtoken=JSONObject(String(Http.request("https://mobileproxy.passport.yandex.net/1/bundle/oauth/token_by_sessionid",Http.form(mapOf("client_id" to "c0ebe342af7d48fbbbfcf2d2eedb8f9e","client_secret" to "ad0a908f0aa341a182a37ecd75bc319e")),"application/x-www-form-urlencoded",mapOf("Ya-Client-Host" to "passport.yandex.ru","Ya-Client-Cookie" to all)))).getString("access_token")
  val credentials=Vault.load(c,"pair_draft").getJSONObject("oauth_client")
  val token=JSONObject(String(Http.request("https://oauth.mobile.yandex.net/1/token",Http.form(mapOf("grant_type" to "x-token","access_token" to xtoken,"client_id" to credentials.getString("client_id"),"client_secret" to credentials.getString("client_secret"))),"application/x-www-form-urlencoded"))).getString("access_token")
  val body=Http.request("https://rpc.alice.yandex.net/ats_client/register_user",byteArrayOf(),headers=mapOf("Authorization" to "OAuth $token","X-Yandex-RtLog" to java.util.UUID.randomUUID().toString().replace("-","")))
  val login=atsLogin(body);Vault.save(c,JSONObject().put("token",token).put("login",login),"account");cookies.cookieStore.removeAll();return true
 }
 private fun atsLogin(data:ByteArray):String{
  var i=0;fun number():Long{var v=0L;var shift=0;while(i<data.size&&shift<64){val b=data[i++].toInt() and 255;v=v or ((b and 127).toLong() shl shift);if(b and 128==0)return v;shift+=7};error("Invalid ATS")}
  while(i<data.size){val tag=number();val field=tag.toInt() ushr 3;when(tag.toInt() and 7){0->number();1->i+=8;5->i+=4;2->{val size=number().toInt();require(size>=0&&i+size<=data.size);if(field==1)return String(data,i,size,Charsets.UTF_8);i+=size};else->error("Invalid ATS")}};error("No ATS login")
 }
}

object Pairing {
 fun prepare(c:Context,link:String):JSONObject{
  val u=Uri.parse(link.trim());require((u.scheme=="yartc"||u.scheme=="alicecall")&&u.host=="pair"){"Нужна ссылка yartc://pair из панели"}
  val target=u.getQueryParameter("url")?:error("Нет адреса колонки");val pin=u.getQueryParameter("pin")?:error("Нет отпечатка");val code=u.getQueryParameter("code")?:error("Нет кода")
  val uri=URI(target);require(uri.scheme=="https"&&uri.host!=null&&uri.rawUserInfo==null&&(uri.path==null||uri.path==""||uri.path=="/")&&uri.query==null&&uri.fragment==null)
  val base=target.trimEnd('/');val response=Http.json("$base/api/claim",JSONObject().put("code",code).put("prepare",true),pin=pin)
  return response.put("url",base).put("pin",pin).put("code",code)
 }
 fun finish(c:Context):String{
  val draft=Vault.load(c,"pair_draft");val account=Vault.load(c,"account")
  val profile=Http.json(draft.getString("url")+"/api/claim",JSONObject().put("code",draft.getString("code")).put("token",account.getString("token")),pin=draft.getString("pin"))
  profile.put("sip",JSONObject().put("login",account.getString("login")).put("token",account.getString("token")).put("terminal_id",java.util.UUID.randomUUID().toString().replace("-","")))
  profile.put("station_url",draft.getString("url"));Vault.validate(profile);Vault.save(c,profile);Vault.delete(c,"pair_draft");return profile.optString("station_label","Мини 3")
 }
}
