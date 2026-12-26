package app.vpsmonitor

import android.app.Activity
import android.app.AlertDialog
import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.Path
import android.graphics.Shader
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.RippleDrawable
import android.os.Bundle
import android.view.Gravity
import android.view.View
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.view.ViewGroup.LayoutParams.WRAP_CONTENT
import android.view.WindowManager
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import kotlin.math.roundToInt

val white = Color.rgb(245, 249, 255)
val muted = Color.rgb(169, 191, 214)
val mint = Color.rgb(120, 245, 214)
val violet = Color.rgb(209, 184, 255)
val peach = Color.rgb(255, 174, 145)
val surface = Color.rgb(23, 37, 51)
val line = Color.rgb(45, 64, 83)
val teal = Color.rgb(23, 68, 66)

fun Context.dp(value: Int) = (resources.displayMetrics.density * value).roundToInt()
fun View.pad(x: Int, y: Int) = setPadding(context.dp(x), context.dp(y), context.dp(x), context.dp(y))
fun Context.box(fill: Int = surface, edge: Int = line, radius: Int = 18) = GradientDrawable().apply {
    cornerRadius = dp(radius).toFloat()
    setColor(fill)
    setStroke(dp(1), edge)
}

fun <T : View> T.tap(action: () -> Unit): T = apply {
    isFocusable = true
    foreground = RippleDrawable(android.content.res.ColorStateList.valueOf(0x3378F5D6), null, context.box())
    setOnClickListener { action() }
}

fun Context.column() = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
fun Context.row() = LinearLayout(this).apply { gravity = Gravity.CENTER_VERTICAL }
fun Context.panel() = column().apply { background = box(); pad(16, 15) }

fun Context.label(value: String, size: Int = 14, color: Int = white, bold: Boolean = false) =
    TextView(this).apply {
        text = value
        textSize = size.toFloat()
        setTextColor(color)
        if (bold) setTypeface(typeface, Typeface.BOLD)
        isSaveEnabled = false
    }

fun LinearLayout.item(child: View, weight: Float = 0f, top: Int = 0, left: Int = 0, height: Int = 0) {
    val width = when {
        weight > 0f -> 0
        orientation == LinearLayout.VERTICAL -> MATCH_PARENT
        else -> WRAP_CONTENT
    }
    val params = LinearLayout.LayoutParams(width, if (height > 0) context.dp(height) else WRAP_CONTENT, weight)
    params.topMargin = context.dp(top)
    params.marginStart = context.dp(left)
    addView(child, params)
}

fun Context.action(text: String, active: Boolean = false, click: () -> Unit) =
    label(text, 15, if (active) mint else white, true).apply {
        background = if (active) box(teal, teal) else box()
        gravity = Gravity.CENTER
        minHeight = dp(48)
        pad(15, 10)
    }.tap(click)

open class SecureActivity : Activity() {
    protected lateinit var content: LinearLayout
    protected lateinit var scroll: ScrollView

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        content = column().apply {
            pad(16, 20)
            importantForAutofill = View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS
            isSaveEnabled = false
        }
        scroll = ScrollView(this).apply {
            fitsSystemWindows = true
            isFillViewport = true
            addView(content)
        }
        setContentView(scroll)
    }

    protected fun AlertDialog.showSecure() {
        window?.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        show()
    }
}

class Plot(context: Context, private val points: List<Point>, private val end: Long,
           private val tint: Int, private val percent: Boolean) : View(context) {
    private val pen = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        strokeCap = Paint.Cap.ROUND
        strokeJoin = Paint.Join.ROUND
        strokeWidth = context.dp(2).toFloat()
    }

    override fun onDraw(canvas: Canvas) {
        val margin = context.dp(4).toFloat()
        val w = width - 2 * margin
        val h = height - 2 * margin
        if (w <= 0 || h <= 0) return
        pen.color = line
        canvas.drawLine(margin, h + margin, w + margin, h + margin, pen)
        if (points.isEmpty()) return
        val lo = if (percent) 0.0 else points.minOf { it.value }
        val hi = if (percent) 100.0 else points.maxOf { it.value }
        val span = (end - points.first().time).coerceIn(30_000L, HISTORY_MS)
        val fill = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            shader = LinearGradient(
                0f, 0f, 0f, height.toFloat(),
                (tint and 0xffffff) or 0x66000000, tint and 0xffffff, Shader.TileMode.CLAMP
            )
        }
        pen.color = tint
        val path = Path()
        var start = 0f
        for ((index, point) in points.withIndex()) {
            val x = margin + w * (1f - (end - point.time).toFloat() / span).coerceIn(0f, 1f)
            val fraction = if (hi == lo) 0.5f else ((point.value - lo) / (hi - lo)).toFloat()
            val y = margin + h * (1f - fraction.coerceIn(0f, 1f))
            if (index == 0 || point.startsLine) {
                start = x
                path.reset()
                path.moveTo(x, y)
            } else path.lineTo(x, y)
            if (index == points.lastIndex || points[index + 1].startsLine) {
                pen.style = Paint.Style.STROKE
                canvas.drawPath(path, pen)
                path.lineTo(x, height.toFloat())
                path.lineTo(start, height.toFloat())
                path.close()
                canvas.drawPath(path, fill)
                pen.style = Paint.Style.FILL
                canvas.drawCircle(x, y, if (index == points.lastIndex) margin else margin / 2f, pen)
            }
        }
    }
}
