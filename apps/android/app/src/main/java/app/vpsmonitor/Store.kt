package app.vpsmonitor

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.AtomicFile
import java.io.File
import java.io.FileNotFoundException
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

// All access to the private configuration runs off the UI thread.
object Store {
    private const val ALIAS = "vps.profiles.v1"
    private const val ANDROID = "AndroidKeyStore"
    private const val TRANSFORMATION = "AES/GCM/NoPadding"
    private const val NONCE = 12

    private fun file(context: Context) = AtomicFile(File(context.noBackupFilesDir, "profiles.v1"))

    private fun key(create: Boolean): SecretKey {
        val store = KeyStore.getInstance(ANDROID).apply { load(null) }
        (store.getKey(ALIAS, null) as? SecretKey)?.let { return it }
        check(create)
        val spec = KeyGenParameterSpec.Builder(
            ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT
        ).setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .setKeySize(256).build()
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, ANDROID)
            .apply { init(spec) }.generateKey()
    }

    @Synchronized
    fun load(context: Context): Configuration {
        val file = file(context)
        val bytes = readProfiles(file.baseFile, file::readFully) ?: return Configuration()
        val cipher = Cipher.getInstance(TRANSFORMATION)
        cipher.init(Cipher.DECRYPT_MODE, key(false), GCMParameterSpec(128, bytes, 0, NONCE))
        val data = cipher.doFinal(bytes, NONCE, bytes.size - NONCE)
        return Configuration.fromStored(data.toString(Charsets.UTF_8))
    }

    @Synchronized
    fun save(context: Context, config: Configuration) {
        require(config.problem() == null)
        val cipher = Cipher.getInstance(TRANSFORMATION)
        cipher.init(Cipher.ENCRYPT_MODE, key(true))
        check(cipher.iv.size == NONCE)
        val bytes = cipher.doFinal(config.storedConfig().toByteArray(Charsets.UTF_8))
        val file = file(context)
        val output = file.startWrite()
        try {
            output.write(cipher.iv)
            output.write(bytes)
            file.finishWrite(output)
        } catch (e: Exception) {
            file.failWrite(output)
            throw e
        }
    }
}

// AtomicFile.openRead() restores a legacy .bak before opening the base file.
// Check for a first launch only after giving that recovery a chance.
internal fun readProfiles(base: File, read: () -> ByteArray): ByteArray? = try {
    read()
} catch (e: FileNotFoundException) {
    // A lone .new is an uncommitted first write, never a saved profile.
    if (base.exists() || File(base.path + ".bak").exists()) throw e
    null
}

// Only local keys, widget assignments, metric preferences and timestamps.
fun Context.preferences() = getSharedPreferences("widget", Context.MODE_PRIVATE)
