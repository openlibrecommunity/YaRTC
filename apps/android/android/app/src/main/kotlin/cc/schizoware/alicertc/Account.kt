package cc.schizoware.alicertc

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import org.json.JSONObject
import java.io.File
import java.net.*
import java.security.MessageDigest
import java.security.cert.X509Certificate
import javax.net.ssl.*

object Http {
 fun request(
  url: String,
  body: ByteArray? = null,
  type: String = "application/json",
  headers: Map<String, String> = emptyMap(),
  cookies: CookieManager? = null,
  pin: String? = null,
  redirects: Int = 0,
  proxy: Proxy? = null
 ): ByteArray {
  val uri = URI(url)
  require(uri.scheme == "https")
  val c = (if (proxy != null) URL(url).openConnection(proxy) else URL(url).openConnection()) as HttpsURLConnection
  if (pin != null) {
   require(pin.matches(Regex("[a-fA-F0-9]{64}")))
   val trust = object : X509TrustManager {
    override fun getAcceptedIssuers() = emptyArray<X509Certificate>()
    override fun checkClientTrusted(chain: Array<X509Certificate>, auth: String) {
     throw java.security.cert.CertificateException("client certificate")
    }
    override fun checkServerTrusted(chain: Array<X509Certificate>, auth: String) {
     require(chain.isNotEmpty())
     chain[0].checkValidity()
     val got = MessageDigest.getInstance("SHA-256").digest(chain[0].encoded).joinToString("") { "%02x".format(it) }
     if (!got.equals(pin, true)) throw java.security.cert.CertificateException("Station fingerprint mismatch")
    }
   }
   c.sslSocketFactory = SSLContext.getInstance("TLS").apply { init(null, arrayOf(trust), null) }.socketFactory
   c.hostnameVerifier = HostnameVerifier { _, session ->
    val got = MessageDigest.getInstance("SHA-256").digest(session.peerCertificates[0].encoded).joinToString("") { "%02x".format(it) }
    got.equals(pin, true)
   }
  }
  c.connectTimeout = 15000
  c.readTimeout = 20000
  c.instanceFollowRedirects = false
  c.setRequestProperty("User-Agent", "Mozilla/5.0 (Linux; Android 16) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Mobile Safari/537.36")
  cookies?.get(uri, emptyMap())?.forEach { (k, v) -> c.setRequestProperty(k, v.joinToString("; ")) }
  headers.forEach { (k, v) -> c.setRequestProperty(k, v) }
  try {
   if (body != null) {
    c.requestMethod = "POST"
    c.doOutput = true
    c.setRequestProperty("Content-Type", type)
    c.outputStream.use { it.write(body) }
   }
   cookies?.put(uri, c.headerFields.filterKeys { it != null })
   val redirect = c.getHeaderField("Location")
   // Redirects stay on the same Yandex host, and never carry credentials:
   // a request with Authorization or a session cookie is not redirected at all.
   val credentials = headers.keys.any { it.equals("Authorization", true) || it.equals("Ya-Client-Cookie", true) }
   if (c.responseCode in listOf(301, 302, 303, 307, 308) && redirect != null && pin == null && !credentials && isYandexHost(uri.host)) {
    require(redirects < 4) { "Слишком много перенаправлений" }
    val next = uri.resolve(redirect)
    require(next.scheme == "https" && next.host.equals(uri.host, true) && next.port == uri.port) { "Перенаправление на другой адрес" }
    return request(next.toString(), if (c.responseCode in listOf(307, 308)) body else null, type, headers, cookies, null, redirects + 1, proxy)
   }
   val ok = c.responseCode in 200..299
   val input = if (ok) c.inputStream else c.errorStream
   val data = input?.use { stream ->
    val out = java.io.ByteArrayOutputStream()
    val b = ByteArray(4096)
    while (true) {
     val n = stream.read(b)
     if (n < 0) break
     require(out.size() + n <= 2097152)
     out.write(b, 0, n)
    }
    out.toByteArray()
   } ?: byteArrayOf()
   if (!ok) {
    val message = try {
     val j = JSONObject(String(data, Charsets.UTF_8))
     j.optString("error_description").ifEmpty {
      j.optString("error").ifEmpty {
       j.optJSONArray("errors")?.join(", ") ?: "HTTP ${c.responseCode}"
      }
     }
    } catch (_: Exception) {
     "HTTP ${c.responseCode}"
    }
    throw java.io.IOException(message.take(160))
   }
   return data
  } finally {
   c.disconnect()
  }
 }

 private fun isYandexHost(host: String?): Boolean {
  val h = host?.lowercase() ?: return false
  return h == "yandex.ru" || h.endsWith(".yandex.ru") || h == "yandex.com" || h.endsWith(".yandex.com") || h == "yandex.net" || h.endsWith(".yandex.net")
 }

 fun form(values: Map<String, String>) =
  values.entries.joinToString("&") { URLEncoder.encode(it.key, "UTF-8") + "=" + URLEncoder.encode(it.value, "UTF-8") }.toByteArray()

 fun json(url: String, j: JSONObject, headers: Map<String, String> = emptyMap(), cookies: CookieManager? = null, pin: String? = null) =
  JSONObject(String(request(url, j.toString().toByteArray(), headers = headers, cookies = cookies, pin = pin), Charsets.UTF_8))
}

data class AccountProfile(
 val login: String,
 val displayName: String,
 val hasPlus: Boolean,
 val avatar: Bitmap?
)

object AccountStore {
 fun isLoggedIn(c: Context): Boolean = Vault.exists(c, "account")

 fun avatarFile(c: Context) = File(c.filesDir, "account-avatar.jpg")

 fun load(c: Context): AccountProfile? {
  if (!isLoggedIn(c)) return null
  return try {
   val j = Vault.load(c, "account")
   val login = j.optString("login", "")
   val name = j.optString("display_name", "").ifBlank { login.ifBlank { "Аккаунт" } }
   val plus = j.optBoolean("has_plus", false)
   val f = avatarFile(c)
   val bmp = if (f.isFile && f.length() in 1..1048576) BitmapFactory.decodeFile(f.absolutePath) else null
   AccountProfile(login, name, plus, bmp)
  } catch (_: Exception) {
   null
  }
 }

 /**
  * Fetches the display name, Plus status and avatar of the signed-in account
  * and stores them. Asks the passport the way Yandex apps do (short_info with
  * the x-token), then login.yandex.ru/info with each token, since the token
  * of a station's OAuth client may lack the login:avatar scope.
  * Returns whether the avatar is now on disk.
  */
 fun refreshProfile(c: Context): Boolean {
  val account = Vault.load(c, "account")
  val xtoken = account.optString("xtoken")
  val token = account.optString("token")
  var name = ""
  var plus: Boolean? = null
  var avatarUrl = ""
  if (xtoken.isNotEmpty()) {
   try {
    val j = JSONObject(String(Http.request(
     "https://mobileproxy.passport.yandex.net/1/bundle/account/short_info/?avatar_size=islands-200",
     headers = mapOf("Authorization" to "OAuth $xtoken")
    ), Charsets.UTF_8))
    if (j.optString("status") == "ok") {
     name = j.optString("display_name")
     if (j.has("has_plus")) plus = j.optBoolean("has_plus")
     if (!j.optBoolean("is_avatar_empty", false)) avatarUrl = j.optString("avatar_url")
    }
   } catch (_: Exception) {
   }
  }
  if (avatarUrl.isEmpty()) {
   for (t in listOf(token, xtoken).filter { it.isNotEmpty() }.distinct()) {
    try {
     val info = JSONObject(String(Http.request(
      "https://login.yandex.ru/info?format=json",
      headers = mapOf("Authorization" to "OAuth $t")
     ), Charsets.UTF_8))
     if (name.isEmpty()) name = info.optString("display_name").ifBlank { info.optString("real_name") }
     if (plus == null && info.has("is_plus")) plus = info.optBoolean("is_plus")
     val id = info.optString("default_avatar_id")
     if (id.isNotEmpty() && !info.optBoolean("is_avatar_empty", false)) {
      avatarUrl = "https://avatars.yandex.net/get-yapic/$id/islands-200"
      break
     }
    } catch (_: Exception) {
    }
   }
  }
  var changed = false
  if (name.isNotBlank() && name != account.optString("display_name")) { account.put("display_name", name); changed = true }
  if (plus == true && !account.optBoolean("has_plus")) { account.put("has_plus", true); changed = true }
  if (changed) Vault.save(c, account, "account")
  if (avatarUrl.isEmpty()) return avatarFile(c).isFile
  val url = when {
   avatarUrl.startsWith("//") -> "https:$avatarUrl"
   else -> avatarUrl
  }.replace("{size}", "islands-200")
  val host = try { URI(url).host?.lowercase().orEmpty() } catch (_: Exception) { "" }
  require(url.startsWith("https://") && (host == "yandex.net" || host.endsWith(".yandex.net"))) { "Неожиданный адрес аватарки" }
  val img = Http.request(url)
  val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
  BitmapFactory.decodeByteArray(img, 0, img.size, bounds)
  require(bounds.outWidth > 0 && img.size <= 1048576) { "Аватарка не распознана" }
  val tmp = File(c.filesDir, "account-avatar.tmp")
  tmp.writeBytes(img)
  require(tmp.renameTo(avatarFile(c)))
  return true
 }

 fun clear(c: Context) {
  Vault.delete(c, "account")
  avatarFile(c).delete()
  SettingsStore.setCloudSent(c, false)
 }
}

class YandexLogin(private val c: Context) {
 private val cookies = CookieManager(null, CookiePolicy.ACCEPT_ALL)
 private var csrf = ""
 private var submit = JSONObject()
 private var started = 0L

 companion object {
  // default mobile passport client used when signing in directly without yartc:// pair_draft
  private const val DEFAULT_CLIENT_ID = "c0ebe342af7d48fbbbfcf2d2eedb8f9e"
  private const val DEFAULT_CLIENT_SECRET = "ad0a908f0aa341a182a37ecd75bc319e"

  fun exchangeAppToken(xtoken: String, clientId: String, clientSecret: String): String {
   val tResp = JSONObject(
    String(
     Http.request(
      "https://oauth.mobile.yandex.net/1/token",
      Http.form(mapOf("grant_type" to "x-token", "access_token" to xtoken, "client_id" to clientId, "client_secret" to clientSecret)),
      "application/x-www-form-urlencoded"
     ),
     Charsets.UTF_8
    )
   )
   val token = tResp.optString("access_token")
   if (token.isEmpty()) {
    val err = tResp.optString("error_description").ifEmpty { tResp.optString("error", "нет токена") }
    throw java.io.IOException("oauth/token: $err")
   }
   return token
  }

  fun registerAts(token: String): String {
   val body = Http.request(
    "https://rpc.alice.yandex.net/ats_client/register_user",
    byteArrayOf(),
    "application/json; charset=utf-8",
    headers = mapOf("Authorization" to "OAuth $token", "X-Yandex-RtLog" to java.util.UUID.randomUUID().toString().replace("-", ""))
   )
   return parseAtsLogin(body)
  }

  fun parseAtsLogin(data: ByteArray): String {
   var i = 0
   fun number(): Long {
    var v = 0L
    var shift = 0
    while (i < data.size && shift < 64) {
     val b = data[i++].toInt() and 255
     v = v or ((b and 127).toLong() shl shift)
     if (b and 128 == 0) return v
     shift += 7
    }
    error("Invalid ATS")
   }
   while (i < data.size) {
    val tag = number()
    val field = tag.toInt() ushr 3
    when (tag.toInt() and 7) {
     0 -> number()
     1 -> i += 8
     5 -> i += 4
     2 -> {
      val size = number().toInt()
      require(size >= 0 && i + size <= data.size)
      if (field == 1) return String(data, i, size, Charsets.UTF_8)
      i += size
     }
     else -> error("Invalid ATS")
    }
   }
   error("No ATS login")
  }
 }

 fun start(): String {
  val page = String(Http.request("https://passport.yandex.ru/pwl-yandex", cookies = cookies), Charsets.UTF_8)
  csrf = Regex("__CSRF__ = \\\"([^\\\"]+)").find(page)?.groupValues?.get(1)
   ?: throw java.io.IOException("Яндекс изменил страницу входа")
  val headers = mapOf("X-CSRF-Token" to csrf)
  submit = Http.json(
   "https://passport.yandex.ru/pwl-yandex/api/passport/auth/password/submit",
   JSONObject().put("retpath", "https://passport.yandex.ru/"),
   headers,
   cookies
  )
  val trackId = submit.optString("track_id").ifEmpty { throw java.io.IOException("Яндекс не вернул track_id") }
  val magic = JSONObject(
   String(
    Http.request(
     "https://passport.yandex.ru/pwl-yandex/api/passport/auth/magic/code",
     Http.form(mapOf("location_id" to "0", "magic_track_id" to trackId, "track_id" to "")),
     "application/x-www-form-urlencoded",
     headers,
     cookies
    ),
    Charsets.UTF_8
   )
  )
  val link = magic.optString("link").ifEmpty { throw java.io.IOException("Яндекс не вернул ссылку входа") }
  started = System.currentTimeMillis()
  return link
 }

 fun poll(): Boolean {
  require(System.currentTimeMillis() - started < 300000) { "QR-код истёк" }
  val headers = mapOf("X-CSRF-Token" to csrf)
  val state = Http.json("https://passport.yandex.ru/pwl-yandex/api/passport/auth/magic/code/status", submit, headers, cookies)
  if (state.optString("state") != "otp_auth_finished") return false
  val trackId = state.optString("trackId").ifEmpty { state.optString("track_id").ifEmpty { submit.optString("track_id") } }
  if (trackId.isEmpty()) throw java.io.IOException("get_session: нет track_id")
  val sessRaw = String(
   Http.request(
    "https://passport.yandex.ru/pwl-yandex/api/passport/sessions/get_session",
    Http.form(mapOf("track_id" to trackId)),
    "application/x-www-form-urlencoded",
    headers,
    cookies
   ),
   Charsets.UTF_8
  )
  val sessJson = try { JSONObject(sessRaw) } catch (_: Exception) { null }
  if (sessJson != null && (sessJson.optString("status") == "error" || sessJson.has("error"))) {
   val err = sessJson.optJSONArray("errors")?.join(", ") ?: sessJson.optString("error", "ошибка сессии")
   throw java.io.IOException("get_session: $err")
  }
  val merged = LinkedHashMap<String, String>()
  cookies.cookieStore.cookies.forEach { hc ->
   val d = hc.domain?.lowercase() ?: ""
   if ((d == "yandex.ru" || d.endsWith(".yandex.ru") || d.isEmpty()) && !hc.hasExpired() && hc.value.isNotEmpty()) {
    merged[hc.name] = hc.value
   }
  }
  val all = merged.entries.joinToString("; ") { "${it.key}=${it.value}" }
  if (!merged.containsKey("Session_id")) throw java.io.IOException("get_session: Яндекс не выдал Session_id")
  val xResp = JSONObject(
   String(
    Http.request(
     "https://mobileproxy.passport.yandex.net/1/bundle/oauth/token_by_sessionid",
     Http.form(mapOf("client_id" to DEFAULT_CLIENT_ID, "client_secret" to DEFAULT_CLIENT_SECRET)),
     "application/x-www-form-urlencoded",
     mapOf("Ya-Client-Host" to "passport.yandex.ru", "Ya-Client-Cookie" to all)
    ),
    Charsets.UTF_8
   )
  )
  val xtoken = xResp.optString("access_token")
  if (xtoken.isEmpty()) {
   val err = xResp.optJSONArray("errors")?.join(", ") ?: xResp.optString("error", "нет access_token")
   throw java.io.IOException("token_by_sessionid: $err")
  }

  val draftClient = if (Vault.exists(c, "pair_draft")) {
   try { Vault.load(c, "pair_draft").optJSONObject("oauth_client") } catch (_: Exception) { null }
  } else null
  val clientId = draftClient?.optString("client_id")?.ifEmpty { DEFAULT_CLIENT_ID } ?: DEFAULT_CLIENT_ID
  val clientSecret = draftClient?.optString("client_secret")?.ifEmpty { DEFAULT_CLIENT_SECRET } ?: DEFAULT_CLIENT_SECRET

  val token = try {
   exchangeAppToken(xtoken, clientId, clientSecret)
  } catch (e: Exception) {
   if (draftClient != null) throw e
   xtoken
  }

  val login = try {
   registerAts(token)
  } catch (_: Exception) {
   ""
  }

  // fetch passport display name, avatar and plus status
  var displayName = login
  var hasPlus = false
  try {
   val infoRaw = Http.request(
    "https://login.yandex.ru/info?format=json",
    headers = mapOf("Authorization" to "OAuth $token")
   )
   val info = JSONObject(String(infoRaw, Charsets.UTF_8))
   displayName = info.optString("display_name")
    .ifBlank { info.optString("real_name") }
    .ifBlank { info.optString("login") }
    .ifBlank { login }
   hasPlus = info.optBoolean("is_plus", false) || checkPlusStatus(token)
  } catch (_: Exception) {
  }

  val account = JSONObject()
   .put("token", token)
   .put("xtoken", xtoken)
   .put("oauth_client_id", clientId)
   .put("login", login.ifBlank { displayName })
   .put("display_name", displayName.ifBlank { "Аккаунт" })
   .put("has_plus", hasPlus)
  Vault.save(c, account, "account")
  try { AccountStore.refreshProfile(c) } catch (_: Exception) {}
  SettingsStore.setOnboardingDone(c, true)
  SettingsStore.setCloudSent(c, false)
  // prepare cloud.json bundle for export/ADB
  CloudSdk.prepareOnLogin(c, token, account.optString("login"))
  cookies.cookieStore.removeAll()
  return true
 }

 private fun checkPlusStatus(token: String): Boolean {
  return try {
   val raw = Http.request(
    "https://api.plus.yandex.net/plus/v1/user/status",
    headers = mapOf("Authorization" to "OAuth $token")
   )
   val j = JSONObject(String(raw, Charsets.UTF_8))
   j.optBoolean("has_plus", false) || j.optString("status").equals("ACTIVE", true)
  } catch (_: Exception) {
   false
  }
 }

 private fun atsLogin(data: ByteArray): String = parseAtsLogin(data)
}

/** A checked yartc://pair link: station address, certificate fingerprint, one-time code. */
data class PairLink(val url: String, val pin: String, val code: String, val local: Boolean)

object Pairing {
 private val PIN = Regex("[a-fA-F0-9]{64}")
 private val CODE = Regex("[a-fA-F0-9]{8,64}")

 /** Validates a pairing link without touching the network. */
 fun parseLink(link: String): PairLink {
  val u = Uri.parse(link.trim())
  require((u.scheme == "yartc" || u.scheme == "alicecall") && u.host == "pair") { "Нужна ссылка подключения колонки" }
  val target = u.getQueryParameter("url") ?: error("Нет адреса колонки")
  val pin = u.getQueryParameter("pin") ?: error("Нет отпечатка")
  val code = u.getQueryParameter("code") ?: error("Нет кода")
  require(PIN.matches(pin)) { "Некорректный отпечаток" }
  require(CODE.matches(code)) { "Некорректный код" }
  val uri = try { URI(target) } catch (_: Exception) { error("Некорректный адрес колонки") }
  require(
   uri.scheme == "https" && !uri.host.isNullOrEmpty() && uri.rawUserInfo == null &&
    (uri.rawPath.isNullOrEmpty() || uri.rawPath == "/") && uri.rawQuery == null && uri.rawFragment == null
  ) { "Адрес колонки должен быть вида https://host:port" }
  return PairLink(target.trimEnd('/'), pin.lowercase(), code, isLocalHost(uri.host))
 }

 /**
  * True for loopback, private, link-local and unique-local IP literals.
  * Host names are never resolved here: a name is treated as external.
  */
 fun isLocalHost(host: String): Boolean {
  val h = host.removePrefix("[").removeSuffix("]")
  if (h.equals("localhost", true)) return true
  if (!android.net.InetAddresses.isNumericAddress(h)) return false
  val a = android.net.InetAddresses.parseNumericAddress(h)
  if (a.isLoopbackAddress || a.isSiteLocalAddress || a.isLinkLocalAddress) return true
  val b = a.address
  return b.size == 16 && (b[0].toInt() and 0xFE) == 0xFC // fc00::/7
 }

 /**
  * Starts pairing: asks the station for its claim draft. Links that came from
  * another app ([external]) may only point at the local network.
  */
 fun prepare(c: Context, link: String, external: Boolean = false): JSONObject {
  val p = parseLink(link)
  require(!external || p.local) { "Ссылка из другого приложения ведёт на внешний адрес. Добавьте колонку вручную, если доверяете ей." }
  val response = Http.json("${p.url}/api/claim", JSONObject().put("code", p.code).put("prepare", true), pin = p.pin)
  return response.put("url", p.url).put("pin", p.pin).put("code", p.code)
 }

 fun finish(c: Context): String {
  val draft = Vault.load(c, "pair_draft")
  val account = Vault.load(c, "account")
  var token = account.optString("token")
  var login = account.optString("login")
  val xtoken = account.optString("xtoken")
  val oauthClient = draft.optJSONObject("oauth_client")
  val clientId = oauthClient?.optString("client_id").orEmpty()
  val clientSecret = oauthClient?.optString("client_secret").orEmpty()
  // The account in the vault changes only once the station accepted the
  // claim and the profile is stored: a failed pairing leaves it as it was.
  var accountChanged = false
  var tokenExchanged = false
  // re-exchange saved x-token with station's oauth_client so ATS/SIP get the right app scopes
  if (clientId.isNotEmpty() && clientSecret.isNotEmpty() && xtoken.isNotEmpty() &&
   (account.optString("oauth_client_id") != clientId || token.isEmpty())
  ) {
   token = YandexLogin.exchangeAppToken(xtoken, clientId, clientSecret)
   login = YandexLogin.registerAts(token)
   account.put("token", token).put("login", login).put("oauth_client_id", clientId)
   accountChanged = true
   tokenExchanged = true
  } else if (token.isNotEmpty()) {
   try {
    val ats = YandexLogin.registerAts(token)
    if (ats.isNotEmpty() && ats != login) {
     login = ats
     account.put("login", login)
     accountChanged = true
    }
   } catch (_: Exception) {
   }
  }
  val profile = Http.json(
   draft.getString("url") + "/api/claim",
   JSONObject().put("code", draft.getString("code")).put("token", token),
   pin = draft.getString("pin")
  )
  profile.put(
   "sip",
   JSONObject()
    .put("login", login)
    .put("token", token)
    .put("terminal_id", java.util.UUID.randomUUID().toString().replace("-", ""))
  )
  profile.put("station_url", draft.getString("url"))
  // With one speaker on the account there is nothing to choose: call it by
  // its exact name, which Alice needs to find it.
  if (profile.optString("speaker").isBlank()) {
   try {
    Speakers.list(c).singleOrNull()?.let { profile.put("speaker", it) }
   } catch (_: Exception) {
   }
  }
  ProfileStore.addOrUpdate(c, profile)
  if (accountChanged) {
   Vault.save(c, account, "account")
   if (tokenExchanged) CloudSdk.prepareOnLogin(c, token, login)
  }
  Vault.delete(c, "pair_draft")
  return profile.optString("station_label", "Колонка")
 }

}

/** The speakers of the signed-in account that can take a call, by name. */
object Speakers {
 private const val URL = "https://iot.quasar.yandex.ru/w/user/devices/speakers/calls/available"

 fun list(c: Context): List<String> {
  val token = Vault.load(c, "account").optString("token")
  require(token.isNotEmpty()) { "Войдите в аккаунт Яндекса" }
  val body = JSONObject(String(Http.request(URL, headers = mapOf("Authorization" to "OAuth $token")), Charsets.UTF_8))
  val items = body.optJSONArray("items") ?: throw java.io.IOException("Яндекс не вернул список колонок")
  val names = LinkedHashSet<String>()
  for (i in 0 until items.length()) {
   val name = items.optJSONObject(i)?.optString("name")?.trim().orEmpty()
   if (name.isNotEmpty()) names.add(name.take(128))
  }
  return names.toList()
 }
}
