package app.vpsmonitor

import android.content.ActivityNotFoundException
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import mobile.Mobile
import java.util.concurrent.Executors

private const val ALLOW_SOURCE = 1
private const val INSTALL = 2
private const val NO_INSTALLER = "Системный установщик APK недоступен на этом устройстве."
private const val PACKAGE_ERROR = "Проверьте версию APK и ключ подписи. Обновление должно быть подписано тем же ключом, что и установленное приложение."

private sealed interface UpdateState {
    class Progress(val text: String) : UpdateState
    data object Current : UpdateState
    class Available(val version: String) : UpdateState
    class Ready(val apk: UpdatePackage, val notice: String? = null) : UpdateState
    class Install(val apk: UpdatePackage, val intent: Intent) : UpdateState
    class Problem(val text: String) : UpdateState
}

// Keep in-flight work across rotation without retaining an activity or using the VPS queue.
private class UpdateSession {
    companion object {
        private val io = Executors.newSingleThreadExecutor()
        private val main = Handler(Looper.getMainLooper())
    }

    var display: ((UpdateState) -> Unit)? = null
    var state: UpdateState = UpdateState.Progress("Проверяем обновления…")
        private set

    fun show(next: UpdateState) {
        state = next
        display?.invoke(next)
    }

    fun run(title: String, error: String, work: () -> UpdateState) {
        show(UpdateState.Progress(title))
        io.execute {
            val result = try {
                work()
            } catch (_: ActivityNotFoundException) {
                UpdateState.Problem(NO_INSTALLER)
            } catch (_: Exception) {
                UpdateState.Problem(error)
            }
            main.post { show(result) }
        }
    }
}

class UpdateActivity : SecureActivity() {
    private lateinit var session: UpdateSession

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val retained = lastNonConfigurationInstance as? UpdateSession
        session = retained ?: UpdateSession()
        if (retained != null) return
        // Android may restart the process after changing the install permission.
        val version = savedInstanceState?.getString("version")
        val digest = savedInstanceState?.getString("sha256")
        if (version != null && digest != null) {
            session.show(UpdateState.Ready(UpdatePackage(version, digest)))
        } else {
            checkUpdates()
        }
    }

    override fun onRetainNonConfigurationInstance(): Any = session

    override fun onSaveInstanceState(outState: Bundle) {
        (session.state as? UpdateState.Ready)?.apk?.let {
            outState.putString("version", it.version)
            outState.putString("sha256", it.sha256)
        }
        super.onSaveInstanceState(outState)
    }

    override fun onResume() {
        super.onResume()
        session.display = ::render
        render(session.state)
    }

    override fun onPause() {
        session.display = null
        super.onPause()
    }

    private fun checkUpdates() {
        session.run("Проверяем обновления…", "Не удалось проверить обновления. Проверьте сеть и повторите попытку.") {
            val next = availableVersion(Mobile.checkUpdate(), BuildConfig.VERSION_NAME)
            if (next == null) UpdateState.Current else UpdateState.Available(next)
        }
    }

    private fun download(version: String) {
        val context = applicationContext
        session.run("Скачиваем и проверяем APK…", "Не удалось скачать или проверить APK. Проверьте сеть и свободное место.") {
            val cache = context.cacheDir
            val apk = UpdatePackage.downloaded(Mobile.downloadUpdate(version, cache.absolutePath), version, cache)
            try {
                context.verifiedInstaller(apk)
                UpdateState.Ready(apk)
            } catch (_: IllegalArgumentException) {
                UpdateState.Problem(PACKAGE_ERROR)
            }
        }
    }

    private fun render(state: UpdateState) {
        if (isFinishing || isDestroyed) return
        if (state is UpdateState.Install) {
            launchInstaller(state)
            return
        }
        content.removeAllViews()
        content.item(label("Обновление приложения", 24, bold = true))
        content.item(label("Установлена версия ${BuildConfig.VERSION_NAME}", color = muted), top = 8)
        content.item(panel().apply {
            when (state) {
                is UpdateState.Progress -> item(label(state.text))
                UpdateState.Current -> item(label("Установлена актуальная версия.", color = mint))
                is UpdateState.Available -> {
                    item(label("Доступна версия ${state.version}", 18, bold = true))
                    item(label("Скачать APK и проверить подпись перед установкой?", color = muted), top = 10)
                    item(action("Скачать APK", true) { download(state.version) }, top = 16)
                }
                is UpdateState.Ready -> {
                    item(label("Версия ${state.apk.version} готова к установке", 18, bold = true))
                    state.notice?.let { item(label(it, color = peach), top = 10) }
                    val allowed = canInstall()
                    if (!allowed) {
                        item(label("Android запросит разрешение на установку из VPS Monitoring. После возврата подтвердите установку в системном окне.", color = muted), top = 10)
                    }
                    item(action(if (allowed) "Установить" else "Открыть разрешения Android", true) {
                        requestInstall(state.apk)
                    }, top = 16)
                }
                is UpdateState.Problem -> {
                    item(label(state.text, color = peach))
                    item(action("Проверить ещё раз", true, ::checkUpdates), top = 16)
                }
                is UpdateState.Install -> Unit
            }
        }, top = 20)
        content.item(action("Вернуться к настройкам") { finish() }, top = 14)
    }

    private fun canInstall() = try {
        packageManager.canRequestPackageInstalls()
    } catch (_: SecurityException) {
        false
    }

    @Suppress("DEPRECATION")
    private fun requestInstall(apk: UpdatePackage) {
        if (!canInstall()) {
            val settings = Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.fromParts("package", packageName, null))
            try {
                startActivityForResult(settings, ALLOW_SOURCE)
            } catch (_: Exception) {
                session.show(UpdateState.Ready(apk, "Настройки установки недоступны на этом устройстве."))
            }
            return
        }
        val context = applicationContext
        session.run("Проверяем пакет…", "APK недоступен или изменился. Скачайте обновление заново.") {
            UpdateState.Install(apk, context.verifiedInstaller(apk))
        }
    }

    @Suppress("DEPRECATION")
    private fun launchInstaller(state: UpdateState.Install) {
        // Consume once, even if Android interrupts the activity before returning a result.
        session.show(UpdateState.Ready(state.apk))
        if (!canInstall()) return
        try {
            startActivityForResult(state.intent, INSTALL)
        } catch (_: Exception) {
            session.show(UpdateState.Ready(state.apk, NO_INSTALLER))
        }
    }

    @Suppress("DEPRECATION", "OVERRIDE_DEPRECATION")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        val apk = (session.state as? UpdateState.Ready)?.apk ?: return
        when (requestCode) {
            ALLOW_SOURCE -> if (canInstall()) requestInstall(apk) else {
                session.show(UpdateState.Ready(apk, "Разрешение не выдано. Установка не началась."))
            }
            INSTALL -> when (resultCode) {
                RESULT_OK -> finish()
                RESULT_CANCELED -> session.show(UpdateState.Ready(apk, "Установка отменена."))
                else -> session.show(UpdateState.Ready(apk, "Android не смог установить обновление."))
            }
        }
    }
}
