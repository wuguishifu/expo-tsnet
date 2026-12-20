package dev.wuguishifu.tsnet

import android.content.Context
import dev.wuguishifu.tsnet.core.tsnetcore.StatusListener
import dev.wuguishifu.tsnet.core.tsnetcore.Tsnetcore
import expo.modules.kotlin.exception.CodedException
import expo.modules.kotlin.exception.Exceptions
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition
import java.io.File
import kotlin.concurrent.thread
import org.json.JSONObject

class ExpoTsnetModule : Module() {
  private val context: Context
    get() = appContext.reactContext ?: throw Exceptions.ReactContextLost()

  override fun definition() = ModuleDefinition {
    Name("ExpoTsnet")

    Events("onStatusChange")

    OnCreate {
      // Never cleared: after a JS reload the next module replaces it, and may already have by the time
      // this one is destroyed.
      Tsnetcore.setStatusListener(
        object : StatusListener {
          override fun onStatus(status: String) = sendEvent("onStatusChange", mapOf("status" to status))
        },
      )
    }

    OnActivityEntersForeground {
      thread { Tsnetcore.resume() }
    }

    AsyncFunction("start") { options: Map<String, Any?> ->
      NetworkWatcher.start(context.applicationContext)
      val config = JSONObject(options)
      // The node's keys identify this device, so they stay out of backups: restored onto another
      // phone, they'd make two devices claim to be the same one.
      config.put("dir", File(context.noBackupFilesDir, "expo-tsnet").absolutePath)
      if (!config.has("hostname")) {
        config.put("hostname", context.applicationInfo.loadLabel(context.packageManager).toString())
      }
      check { Tsnetcore.start(config.toString()) }
    }

    AsyncFunction<Unit>("stop") {
      Tsnetcore.stop()
    }

    AsyncFunction<Unit>("login") {
      check { Tsnetcore.login() }
    }

    AsyncFunction<Unit>("logout") {
      check { Tsnetcore.logout() }
    }

    AsyncFunction<String>("getPeers") {
      check { Tsnetcore.peers() }
    }

    Function("getStatus") {
      Tsnetcore.status()
    }

    Function("getLogs") {
      Tsnetcore.logs()
    }
  }

  /** Runs a Go function, which throws a plain Exception when it fails. */
  private fun <T> check(body: () -> T): T =
    try {
      body()
    } catch (e: Exception) {
      throw CodedException("ERR_TSNET", e.message, e)
    }
}
