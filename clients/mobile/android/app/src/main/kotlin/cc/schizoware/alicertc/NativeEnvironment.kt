package cc.schizoware.alicertc

import android.content.Context
import android.net.ConnectivityManager
import android.os.Build
import cc.schizoware.alicertc.core.mobile.Mobile
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.net.InetAddress
import java.security.KeyStore
import javax.net.ssl.TrustManagerFactory
import javax.net.ssl.X509TrustManager

/** Hands the Go core what only Android knows: trust roots, DNS and resolved call hosts. */
object NativeEnvironment {
 /** Configures the core for the active network and returns the CA bundle for the config's ca_file. */
 fun configure(c: Context, memoryLimitMiB: Int = 64): File {
  // Android's trust store includes user-installed roots, which Go does not read.
  val roots = File(c.filesDir, "android-trust.pem")
  val factory = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm()).apply { init(null as KeyStore?) }
  roots.outputStream().buffered().use { out ->
   factory.trustManagers.filterIsInstance<X509TrustManager>().forEach { trust ->
    trust.acceptedIssuers.forEach { cert ->
     val pem = "-----BEGIN CERTIFICATE-----\n" + android.util.Base64.encodeToString(cert.encoded, 2) + "\n-----END CERTIFICATE-----\n"
     out.write(pem.toByteArray(Charsets.US_ASCII))
    }
   }
  }
  val cm = c.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
  val lp = cm.getLinkProperties(cm.activeNetwork) ?: throw java.io.IOException("Нет сети")
  val dns = lp.dnsServers.sortedBy { it.address.size }.joinToString(",") { it.hostAddress ?: "" }
  val hosts = JSONObject()
  for (host in arrayOf("alicesbc.tel.yandex.net", "uniproxy.alice.yandex.net")) {
   try {
    hosts.put(host, JSONArray(InetAddress.getAllByName(host).sortedBy { it.address.size }.map { it.hostAddress }))
   } catch (_: Exception) {
   }
  }
  Mobile.setPlatform(Build.VERSION.SDK_INT.toLong(), dns, hosts.toString(), memoryLimitMiB.toLong())
  return roots
 }
}
