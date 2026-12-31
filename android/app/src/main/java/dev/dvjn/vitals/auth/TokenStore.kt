package dev.dvjn.vitals.auth

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import dev.dvjn.vitals.api.json
import java.io.File
import java.security.KeyStore
import java.util.Base64
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import kotlinx.serialization.Serializable

/** The signed-in session: which server, the app's client there, and its tokens. */
@Serializable
data class Session(
    val serverUrl: String,
    val tokenEndpoint: String,
    val revocationEndpoint: String? = null,
    val clientId: String,
    val accessToken: String,
    val refreshToken: String,
    val expiresAtEpochSecond: Long,
)

interface SessionStore {
    fun load(): Session?
    fun save(session: Session)
    fun clear()
}

/** Seals bytes; the app's sealing is an AES-GCM key held by the Android Keystore. */
interface Sealer {
    fun seal(plain: ByteArray): ByteArray
    fun open(sealed: ByteArray): ByteArray
}

/** Keeps the session in a file, sealed by [sealer]. A file that won't open is dropped. */
class FileSessionStore(private val file: File, private val sealer: Sealer) : SessionStore {
    override fun load(): Session? {
        if (!file.exists()) return null
        return runCatching {
            val plain = sealer.open(Base64.getDecoder().decode(file.readText()))
            json.decodeFromString(Session.serializer(), plain.decodeToString())
        }.getOrElse {
            file.delete()
            null
        }
    }

    override fun save(session: Session) {
        val sealed = sealer.seal(json.encodeToString(Session.serializer(), session).encodeToByteArray())
        val tmp = File(file.parentFile, file.name + ".tmp")
        tmp.outputStream().use {
            it.write(Base64.getEncoder().encode(sealed))
            it.fd.sync() // Or a power cut after the rename can leave an empty file.
        }
        tmp.renameTo(file)
    }

    override fun clear() {
        file.delete()
    }

    companion object {
        fun create(context: Context) =
            FileSessionStore(File(context.noBackupFilesDir, "session.sealed"), KeystoreSealer("vitals-session"))
    }
}

class KeystoreSealer(private val alias: String) : Sealer {
    private fun key(): SecretKey {
        val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (ks.getKey(alias, null) as? SecretKey)?.let { return it }
        val spec = KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .setKeySize(256)
            .build()
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").run {
            init(spec)
            generateKey()
        }
    }

    override fun seal(plain: ByteArray): ByteArray {
        val cipher = Cipher.getInstance(TRANSFORMATION).apply { init(Cipher.ENCRYPT_MODE, key()) }
        val iv = cipher.iv
        return byteArrayOf(iv.size.toByte()) + iv + cipher.doFinal(plain)
    }

    override fun open(sealed: ByteArray): ByteArray {
        val ivLen = sealed[0].toInt()
        val iv = sealed.copyOfRange(1, 1 + ivLen)
        val cipher = Cipher.getInstance(TRANSFORMATION).apply {
            init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, iv))
        }
        return cipher.doFinal(sealed, 1 + ivLen, sealed.size - 1 - ivLen)
    }

    private companion object {
        const val TRANSFORMATION = "AES/GCM/NoPadding"
    }
}
