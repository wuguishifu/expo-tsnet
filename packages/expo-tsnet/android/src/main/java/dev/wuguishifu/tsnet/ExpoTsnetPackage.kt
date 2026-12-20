package dev.wuguishifu.tsnet

import android.app.Application
import android.content.Context
import android.content.pm.PackageManager
import expo.modules.core.interfaces.ApplicationLifecycleListener
import expo.modules.core.interfaces.Package

class ExpoTsnetPackage : Package {
  override fun createApplicationLifecycleListeners(context: Context): List<ApplicationLifecycleListener> =
    listOf(
      object : ApplicationLifecycleListener {
        // React Native and Expo build their HTTP clients once, before JS runs.
        override fun onCreate(application: Application) {
          if (isFetchRoutingEnabled(application)) {
            TsnetOkHttp.install(application)
          }
        }
      },
    )

  /** Set by the config plugin's `routeFetch` option. */
  private fun isFetchRoutingEnabled(context: Context): Boolean {
    val info = context.packageManager.getApplicationInfo(context.packageName, PackageManager.GET_META_DATA)
    return info.metaData?.getBoolean("dev.wuguishifu.tsnet.ROUTE_FETCH", true) ?: true
  }
}
