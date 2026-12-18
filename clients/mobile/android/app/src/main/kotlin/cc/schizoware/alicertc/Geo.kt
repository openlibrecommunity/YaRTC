package cc.schizoware.alicertc

import cc.schizoware.alicertc.core.mobile.Mobile
import org.json.JSONObject

/** Where the tunnel exits, from Mobile.geoIP (ipinfo.io, ipwho.is). */
data class Geo(
 val ip: String,
 val country: String = "",
 val countryCode: String = "",
 val region: String = "",
 val city: String = "",
 val org: String = "",
) {
 /** "🇩🇪 Германия, Берлин"; the IP when nothing else is known. */
 fun place(): String {
  val name = listOf(country, city.takeIf { it != country }.orEmpty()).filter { it.isNotBlank() }.joinToString(", ")
  if (name.isEmpty()) return ip
  val flag = flag(countryCode)
  return if (flag.isEmpty()) name else "$flag $name"
 }

 fun toMap(): Map<String, Any?> = mapOf(
  "ip" to ip, "country" to country, "countryCode" to countryCode,
  "region" to region, "city" to city, "org" to org,
 )

 companion object {
  /** Looks the exit up through the core's SOCKS5 port; throws when both APIs fail. */
  fun lookup(socksPort: Int): Geo {
   val o = JSONObject(Mobile.geoIP(socksPort.toLong()))
   return Geo(
    ip = o.optString("ip"),
    country = o.optString("country"),
    countryCode = o.optString("countryCode"),
    region = o.optString("region"),
    city = o.optString("city"),
    org = o.optString("org"),
   )
  }

  /** Regional-indicator emoji for an ISO 3166 code: "DE" → 🇩🇪. */
  fun flag(code: String): String {
   if (code.length != 2 || !code.all { it in 'A'..'Z' }) return ""
   val sb = StringBuilder()
   for (ch in code) sb.appendCodePoint(0x1F1E6 + (ch - 'A'))
   return sb.toString()
  }
 }
}
