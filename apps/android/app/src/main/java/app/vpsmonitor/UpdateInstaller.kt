package app.vpsmonitor

import android.content.Context
import android.content.Intent
import android.content.pm.ApplicationInfo
import android.content.pm.PackageInfo
import android.content.pm.PackageManager
import android.content.pm.Signature
import android.os.Build
import androidx.core.content.FileProvider

class UpdateProvider : FileProvider()

@Suppress("DEPRECATION")
private fun PackageInfo.signers(): Set<Signature> =
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) signingInfo?.apkContentsSigners.orEmpty().toSet()
    else signatures.orEmpty().toSet()

// Archive parsing and hashing must run off the main thread.
@Suppress("DEPRECATION")
internal fun Context.verifiedInstaller(update: UpdatePackage): Intent {
    val file = update.verifiedFile(cacheDir)
    val flags = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
        PackageManager.GET_SIGNING_CERTIFICATES
    } else {
        PackageManager.GET_SIGNATURES
    }
    val installed = packageManager.getPackageInfo(packageName, flags)
    val archive = requireNotNull(packageManager.getPackageArchiveInfo(file.absolutePath, flags))
    require(archive.packageName == packageName && archive.versionName == update.version)
    require(requireNotNull(archive.applicationInfo).flags and ApplicationInfo.FLAG_DEBUGGABLE == 0)
    val newer = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
        archive.longVersionCode > installed.longVersionCode
    } else {
        archive.versionCode > installed.versionCode
    }
    val expected = installed.signers()
    require(newer && expected.isNotEmpty() && archive.signers() == expected)

    val uri = FileProvider.getUriForFile(this, "$packageName.updates", file)
    val intent = Intent(Intent.ACTION_INSTALL_PACKAGE)
        .setDataAndType(uri, "application/vnd.android.package-archive")
        .addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        .putExtra(Intent.EXTRA_RETURN_RESULT, true)
    val handlers = packageManager.queryIntentActivities(
        intent, PackageManager.MATCH_DEFAULT_ONLY or PackageManager.MATCH_SYSTEM_ONLY
    )
    val installer = handlers.firstOrNull { it.activityInfo.exported }?.activityInfo
        ?: throw android.content.ActivityNotFoundException()
    return intent.setClassName(installer.packageName, installer.name)
}
