package cc.schizoware.alicertc

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import org.json.JSONObject
import java.io.*
import java.security.KeyStore
import javax.crypto.*
import javax.crypto.spec.GCMParameterSpec

object Vault {
 private fun file(c:Context,name:String)=File(c.filesDir,if(name=="session") "session.encrypted" else "$name.encrypted")
 private fun alias(name:String)=if(name=="session") "alice-rtc-session-v1" else "alice-call-$name-v1"
 private fun key(name:String):SecretKey {
  val store=KeyStore.getInstance("AndroidKeyStore").apply{load(null)}
  if(store.containsAlias(alias(name)))return store.getKey(alias(name),null) as SecretKey
  return KeyGenerator.getInstance("AES","AndroidKeyStore").apply{init(KeyGenParameterSpec.Builder(alias(name),KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT).setBlockModes("GCM").setEncryptionPaddings("NoPadding").build())}.generateKey()
 }
 fun exists(c:Context,name:String="session")=file(c,name).exists()
 fun save(c:Context,j:JSONObject,name:String="session"){
  val bytes=j.toString().toByteArray(Charsets.UTF_8);require(bytes.size<=65536)
  val cipher=Cipher.getInstance("AES/GCM/NoPadding").apply{init(Cipher.ENCRYPT_MODE,key(name))}
  val tmp=File(c.filesDir,"$name.encrypted.tmp")
  FileOutputStream(tmp).use{it.write(cipher.iv.size);it.write(cipher.iv);it.write(cipher.doFinal(bytes));it.fd.sync()}
  java.nio.file.Files.move(tmp.toPath(),file(c,name).toPath(),java.nio.file.StandardCopyOption.REPLACE_EXISTING)
 }
 fun load(c:Context,name:String="session"):JSONObject{
  val bytes=file(c,name).readBytes();require(bytes.size in 30..131072&&bytes[0].toInt()==12)
  val cipher=Cipher.getInstance("AES/GCM/NoPadding").apply{init(Cipher.DECRYPT_MODE,key(name),GCMParameterSpec(128,bytes.copyOfRange(1,13)))}
  return JSONObject(String(cipher.doFinal(bytes.copyOfRange(13,bytes.size)),Charsets.UTF_8))
 }
 fun delete(c:Context,name:String="session"){file(c,name).delete();KeyStore.getInstance("AndroidKeyStore").apply{load(null);deleteEntry(alias(name))}}
 fun validate(j:JSONObject){val sip=j.getJSONObject("sip");require(sip.getString("token").length>=20);require(sip.getString("login").matches(Regex("[A-Za-z0-9_.+\\-]{1,128}")));require(android.util.Base64.decode(j.getString("pairing_key"),0).size==32);j.getJSONObject("cloud")}
 fun migrate(c:Context){if(exists(c)&&!exists(c,"account")){val s=load(c).getJSONObject("sip");save(c,JSONObject().put("token",s.getString("token")).put("login",s.getString("login")),"account")}}
}
