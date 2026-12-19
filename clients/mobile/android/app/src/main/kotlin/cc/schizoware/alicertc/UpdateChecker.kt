package cc.schizoware.alicertc

import android.content.Context
import org.json.JSONObject

data class ReleaseInfo(
 val version: String,
 val url: String,
 val notes: String
)

object UpdateChecker {
 private const val LATEST_URL = "https://api.github.com/repos/openlibrecommunity/YaRTC/releases/latest"
 private const val RELEASES = "https://github.com/openlibrecommunity/YaRTC/releases"
 private const val TRUSTED_PREFIX = "https://github.com/openlibrecommunity/YaRTC/"

 /** The release page only if it is in this repository; otherwise the releases list. */
 fun trustedUrl(url: String): String {
  val u = url.trim()
  if (!u.startsWith(TRUSTED_PREFIX) || u.any { it.isWhitespace() || it == '\\' } || u.contains("/../") || u.contains("@")) return RELEASES
  return u
 }

 fun currentVersion(c: Context): String {
  return try {
   c.packageManager.getPackageInfo(c.packageName, 0).versionName ?: "0.5.0"
  } catch (_: Exception) {
   "0.5.0"
  }
 }

 fun checkLatest(c: Context): ReleaseInfo? {
  val raw = Http.request(
   LATEST_URL,
   headers = mapOf("Accept" to "application/vnd.github+json")
  )
  val j = JSONObject(String(raw, Charsets.UTF_8))
  val tag = j.optString("tag_name", "").trim().removePrefix("v")
  if (tag.isEmpty()) return null
  val current = currentVersion(c).trim().removePrefix("v")
  if (!isNewer(tag, current)) return null
  val url = trustedUrl(j.optString("html_url", RELEASES))
  val notes = j.optString("body", "").trim().take(500)
  return ReleaseInfo(tag, url, notes)
 }

 fun isNewer(remote: String, local: String): Boolean {
  val r = remote.split(".", "-", "_").mapNotNull { it.toIntOrNull() }
  val l = local.split(".", "-", "_").mapNotNull { it.toIntOrNull() }
  val max = maxOf(r.size, l.size)
  for (i in 0 until max) {
   val rv = r.getOrElse(i) { 0 }
   val lv = l.getOrElse(i) { 0 }
   if (rv != lv) return rv > lv
  }
  return false
 }
}
