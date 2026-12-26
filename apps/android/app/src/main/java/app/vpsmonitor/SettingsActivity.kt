package app.vpsmonitor

import android.app.AlertDialog
import android.os.Bundle
import android.text.InputType
import android.view.View
import android.view.inputmethod.EditorInfo
import android.widget.EditText
import android.widget.ScrollView

class SettingsActivity : SecureActivity() {
    private lateinit var config: Configuration

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        content.item(label("Открываем настройки…", color = muted))
        Gateway.io.execute {
            val loaded = runCatching { Store.load(this) }.getOrNull()
            runOnUiThread {
                if (isDestroyed) return@runOnUiThread
                if (loaded == null) {
                    content.removeAllViews()
                    content.item(label("Не удалось открыть хранилище. Настройки не изменены.", color = peach))
                    return@runOnUiThread
                }
                config = loaded
                render()
            }
        }
    }

    private fun render() {
        content.removeAllViews()
        content.item(row().apply {
            item(label("Мои серверы", 24, bold = true), 1f)
            item(action("Готово", true) { finish() })
        })
        content.item(label("Задайте короткое имя для виджета. Используйте отдельный токен для каждой VPS и каждого устройства.", color = muted), top = 14)
        config.servers.forEach { server ->
            content.item(row().apply {
                background = box()
                pad(16, 16)
                item(label(server.name, 18, bold = true), 1f)
                item(label("Изменить  ›", color = mint))
            }.tap { edit(server) }, top = 12)
        }
        if (config.servers.size < 16) {
            content.item(action("＋  Добавить VPS", true) { edit(null) }, top = 16)
        }
        val mode = if (config.demo) "Демо включено" else "Демо выключено"
        content.item(panel().apply {
            item(label(mode, 18, bold = true))
            item(label("В демо показываются только вымышленные серверы. Сохранённые подключения остаются на устройстве.", color = muted), top = 6)
            if (config.servers.isNotEmpty()) {
                item(action(if (config.demo) "Вернуться к моим VPS" else "Включить демо") {
                    save(Configuration(config.servers, !config.demo))
                }, top = 12)
            }
        }, top = 22)
        content.item(label("Для виджета добавьте VPS Monitoring на домашний экран и выберите сервер. Два показателя можно заменить в его карточке.", color = muted), top = 16)
    }

    private fun field(hintText: String, kind: Int, initial: String = "") = EditText(this).apply {
        hint = hintText
        isSingleLine = true
        inputType = InputType.TYPE_CLASS_TEXT or kind or InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS
        imeOptions = imeOptions or EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING
        isSaveEnabled = false
        importantForAutofill = View.IMPORTANT_FOR_AUTOFILL_NO
        setText(initial)
    }

    private fun edit(old: Server?) {
        val name = field("Название", InputType.TYPE_TEXT_VARIATION_NORMAL, old?.name.orEmpty())
        val address = field("Адрес HTTPS", InputType.TYPE_TEXT_VARIATION_URI, old?.url.orEmpty())
        val certificate = field("Сертификат сервера (необязательно)", InputType.TYPE_TEXT_VARIATION_NORMAL,
            old?.certificateDer.orEmpty())
        val secret = field(if (old == null) "Токен" else "Новый токен", InputType.TYPE_TEXT_VARIATION_PASSWORD)
        val message = label("", color = peach)
        val form = column().apply {
            pad(20, 8)
            item(name)
            item(address, top = 10)
            item(certificate, top = 10)
            item(label("Вставьте certificate_der одной строкой. Для системного доверия оставьте поле пустым.", 13, muted), top = 5)
            item(secret, top = 10)
            if (old != null) {
                item(label("Если адрес и сертификат прежние, оставьте поле токена пустым для сохранения текущего токена.", 13, muted), top = 5)
            }
            item(message, top = 6)
        }
        val builder = AlertDialog.Builder(this).setTitle(if (old == null) "Новая VPS" else "Подключение")
            .setView(ScrollView(this).apply { addView(form) })
            .setPositiveButton("Сохранить", null)
            .setNegativeButton("Отмена", null)
        if (old != null) builder.setNeutralButton("Удалить") { _, _ ->
            AlertDialog.Builder(this).setTitle("Удалить VPS с устройства?")
                .setMessage("Для повторного подключения потребуется токен.")
                .setPositiveButton("Удалить") { _, _ ->
                    val rest = config.servers - old
                    save(Configuration(rest, rest.isEmpty() || config.demo))
                }.setNegativeButton("Отмена", null).create().showSecure()
        }
        val dialog = builder.create()
        dialog.showSecure()
        dialog.getButton(AlertDialog.BUTTON_POSITIVE).setOnClickListener {
            val candidate = config.edited(old, name.text.toString().trim(), address.text.toString().trim(),
                secret.text.toString().trim(), certificate.text.toString().trim())
            if (candidate == null) {
                message.text = "При изменении адреса или сертификата нужен новый токен"
                return@setOnClickListener
            }
            candidate.problem()?.let {
                message.text = it
                return@setOnClickListener
            }
            dialog.dismiss()
            save(candidate)
        }
    }

    private fun save(candidate: Configuration) {
        content.removeAllViews()
        content.item(label("Сохраняем…", color = muted))
        Gateway.io.execute {
            val saved = runCatching {
                Store.save(this, candidate)
                MonitorWidget.forgetServers(this, config.removedBy(candidate))
                true
            }.getOrDefault(false)
            if (saved) MonitorWidget.requestIfPlaced(this, ensureRefresh = true)
            runOnUiThread {
                if (isDestroyed) return@runOnUiThread
                if (saved) config = candidate
                render()
                if (!saved) content.item(label("Не удалось сохранить настройки", color = peach), top = 15)
            }
        }
    }
}
