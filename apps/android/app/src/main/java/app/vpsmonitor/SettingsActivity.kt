package app.vpsmonitor

import android.app.AlertDialog
import android.content.ContentResolver
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.text.InputFilter
import android.text.InputType
import android.text.method.PasswordTransformationMethod
import android.view.View
import android.view.inputmethod.EditorInfo
import android.widget.CheckBox
import android.widget.EditText
import android.widget.ScrollView

private const val PICK_PROFILES = 1

class SettingsActivity : SecureActivity() {
    private lateinit var config: Configuration
    private var pendingDocument: Uri? = null
    private var busy = false

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        content.item(label("Открываем настройки…", color = muted))
        Gateway.io.execute {
            val loaded = runCatching { Store.load(this) }.getOrNull()
            runOnUiThread {
                if (isFinishing || isDestroyed) return@runOnUiThread
                if (loaded == null) {
                    content.removeAllViews()
                    content.item(label("Не удалось открыть хранилище. Настройки не изменены.", color = peach))
                    updatePanel()
                    return@runOnUiThread
                }
                config = loaded
                // The picker can return before the recreated activity has loaded the store.
                val document = pendingDocument
                pendingDocument = null
                if (document == null) render() else readImport(document)
            }
        }
    }

    private fun render(notice: String? = null) {
        content.removeAllViews()
        content.item(row().apply {
            item(label("Мои серверы", 24, bold = true), 1f)
            item(action("Готово", true) { finish() })
        })
        if (notice != null) {
            scroll.scrollTo(0, 0)
            content.item(label(notice, color = peach), top = 12)
        }
        content.item(label("Задайте короткое имя для виджета. Используйте отдельный токен для каждой VPS и каждого устройства.", color = muted), top = 14)
        config.servers.forEach { server ->
            content.item(panel().apply {
                item(row().apply {
                    minimumHeight = dp(44)
                    item(label(server.name, 18, bold = true), 1f)
                    item(label("Изменить  ›", color = mint))
                }.tap { edit(server) })
                item(action("Подписи Xray   ·   ${server.xrayNames.size}") { editNames(server) }, top = 6)
            }, top = 12)
        }
        if (config.servers.size < 16) {
            content.item(action("＋  Добавить VPS", true) { edit(null) }, top = 16)
        }
        content.item(action("Импорт подключений") { pickImport() }, top = 12)
        content.item(panel().apply {
            item(label(if (config.demo) "Тестовые данные" else "Ваши подключения", 18, bold = true))
            item(label("Тестовые показатели и аккаунты создаются на телефоне. Подключения к VPS в этом режиме нет.", color = muted), top = 6)
            if (config.servers.isNotEmpty()) {
                item(action(if (config.demo) "Вернуться к моим VPS" else "Показать пример") {
                    save(Configuration(config.servers, !config.demo))
                }, top = 12)
            }
        }, top = 22)
        content.item(label("Нажмите на название VPS в виджете, чтобы сменить сервер. Нажмите на показатели, чтобы открыть подробности.", color = muted), top = 16)
        updatePanel()
    }

    private fun updatePanel() {
        content.item(panel().apply {
            item(label("VPS Monitoring  ·  ${BuildConfig.VERSION_NAME}", 18, bold = true))
            item(action("Проверить обновления") {
                startActivity(Intent(this@SettingsActivity, UpdateActivity::class.java))
            }, top = 12)
        }, top = 20)
    }

    @Suppress("DEPRECATION")
    private fun pickImport() {
        if (busy) return
        busy = true
        val picker = Intent(Intent.ACTION_OPEN_DOCUMENT).apply {
            addCategory(Intent.CATEGORY_OPENABLE)
            type = "*/*"
        }
        try {
            startActivityForResult(picker, PICK_PROFILES)
        } catch (_: Exception) {
            busy = false
            render("Не удалось открыть выбор файла.")
        }
    }

    @Suppress("DEPRECATION", "OVERRIDE_DEPRECATION")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode != PICK_PROFILES || isFinishing || isDestroyed) return
        busy = false
        if (resultCode != RESULT_OK) return
        val document = data?.data ?: Uri.EMPTY
        if (::config.isInitialized) readImport(document) else pendingDocument = document
    }

    private fun <T : Any> importTask(title: String, work: () -> T, done: (T?) -> Unit) {
        if (busy) return
        busy = true
        content.removeAllViews()
        scroll.scrollTo(0, 0)
        content.item(label(title, color = muted))
        Gateway.io.execute {
            val result = try { work() } catch (_: Exception) { null }
            runOnUiThread {
                if (isFinishing || isDestroyed) return@runOnUiThread
                busy = false
                done(result)
            }
        }
    }

    private fun readImport(document: Uri) {
        importTask("Читаем файл…", {
            require(document.scheme == ContentResolver.SCHEME_CONTENT && !document.authority.isNullOrEmpty())
            requireNotNull(contentResolver.openInputStream(document)).use { ProfileImport.read(it) }
        }) { file ->
            if (file == null) render("Не удалось прочитать файл импорта. Выберите файл заново.")
            else askCode(file)
        }
    }

    private fun askCode(file: ByteArray, retry: Boolean = false) {
        content.removeAllViews()
        content.item(label("Импорт подключений", 24, bold = true))
        content.item(label("Введите 8 групп по 4 символа с компьютера. Дефисы можно пропустить.", color = muted), top = 12)
        val secret = field("Код импорта", InputType.TYPE_TEXT_VARIATION_PASSWORD).apply {
            filters = arrayOf(InputFilter.LengthFilter(96))
        }
        val error = label(if (retry) "Не удалось импортировать подключения. Проверьте код и файл." else "", 14, peach)
        content.item(secret, top = 14)
        content.item(CheckBox(this).apply {
            text = "Показать код"
            isSaveEnabled = false
            setOnCheckedChangeListener { _, show ->
                secret.transformationMethod = if (show) null else PasswordTransformationMethod.getInstance()
                secret.setSelection(secret.length())
            }
        }, top = 8)
        content.item(error, top = 6)
        content.item(action("Проверить", true) {
            val code = secret.text.toString().replace(" ", "").replace("-", "")
            if (!code.matches(Regex("[0-9a-fA-F]{32}"))) {
                error.text = "Нужно 32 символа от 0 до 9 и от A до F."
                return@action
            }
            secret.text.clear()
            val current = config
            importTask("Проверяем файл…", { ProfileImport.merge(current, file, code) }) { next ->
                when {
                    next == null -> askCode(file, retry = true)
                    next === current -> render("Все подключения из файла уже добавлены.")
                    else -> confirmImport(next)
                }
            }
        }, top = 14)
        content.item(action("Отмена") {
            secret.text.clear()
            render()
        }, top = 10)
    }

    private fun confirmImport(next: Configuration) {
        val added = next.servers.filter { server -> config.servers.none { it.id == server.id } }
        content.removeAllViews()
        content.item(label("Добавить подключения?", 24, bold = true))
        content.item(label("Проверьте адреса VPS. Существующие подключения сохранятся.", color = muted), top = 12)
        added.forEach { server ->
            content.item(panel().apply {
                item(label(server.name, 18, bold = true))
                item(label(server.url, color = mint), top = 6)
                if (server.certificateDer.isNotEmpty()) item(label("Сертификат из файла", 13, muted), top = 6)
            }, top = 12)
        }
        content.item(action("Добавить (${added.size})", true) { save(next) }, top = 16)
        content.item(action("Отмена") { render() }, top = 10)
    }

    private fun field(hintText: String, kind: Int, initial: String = "", multiline: Boolean = false) = EditText(this).apply {
        hint = hintText
        isSingleLine = !multiline
        inputType = InputType.TYPE_CLASS_TEXT or kind or InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS
        if (multiline) inputType = inputType or InputType.TYPE_TEXT_FLAG_MULTI_LINE
        imeOptions = imeOptions or EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING
        isSaveEnabled = false
        importantForAutofill = View.IMPORTANT_FOR_AUTOFILL_NO
        setText(initial)
    }

    private fun editNames(server: Server) {
        val entries = field("Псевдоним = email", InputType.TYPE_TEXT_VARIATION_NORMAL,
            server.xrayNames.editorText(), multiline = true).apply {
            minLines = 3
            gravity = android.view.Gravity.TOP
        }
        val error = label("", 13, peach)
        val form = column().apply {
            pad(20, 8)
            item(label("Введите пары из настроек Xray и сборщика по одной на строку. Подписи хранятся только на этом устройстве.", color = muted))
            item(label("Клён = maple@example.invalid", 14, mint), top = 8)
            item(entries, top = 12)
            item(label("Удалите строку, чтобы снова видеть псевдоним.", 13, muted), top = 6)
            item(error)
        }
        val dialog = AlertDialog.Builder(this).setTitle("Подписи Xray · ${server.name}")
            .setView(ScrollView(this).apply { addView(form) })
            .setPositiveButton("Сохранить", null).setNegativeButton("Отмена", null).create()
        dialog.showSecure()
        dialog.getButton(AlertDialog.BUTTON_POSITIVE).setOnClickListener {
            val names = XrayNames.parse(entries.text.toString())
            if (names == null) {
                error.text = "Проверьте формат строк и уберите повторы. Лимит каждого поля — 256 знаков."
                return@setOnClickListener
            }
            dialog.dismiss()
            save(config.withNames(server, names))
        }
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
                .setMessage("С телефона исчезнут настройки и подписи Xray для этой VPS. Токен останется действующим на сервере.")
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
        if (busy || isFinishing || isDestroyed) return
        busy = true
        val before = config
        content.removeAllViews()
        scroll.scrollTo(0, 0)
        content.item(label("Сохраняем…", color = muted))
        Gateway.io.execute {
            // A second settings screen may have saved changes during the preview.
            val stored = runCatching {
                val latest = Store.load(this)
                if (latest.storedConfig() != before.storedConfig()) return@runCatching latest
                Store.save(this, candidate)
                candidate
            }.getOrNull()
            val notice = when {
                stored == null -> "Не удалось сохранить настройки."
                stored !== candidate -> "Настройки изменились. Проверьте подключения и повторите действие."
                else -> try {
                    MonitorWidget.forgetServers(this, before.removedBy(candidate))
                    MonitorWidget.requestIfPlaced(this, ensureRefresh = true)
                    null
                } catch (_: Exception) {
                    "Настройки сохранены. Обновите виджеты вручную."
                }
            }
            runOnUiThread {
                if (isFinishing || isDestroyed) return@runOnUiThread
                busy = false
                if (stored != null) config = stored
                render(notice)
            }
        }
    }
}
