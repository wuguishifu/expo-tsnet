package dev.wuguishifu.tsnet

import android.content.Context
import com.facebook.react.modules.network.OkHttpClientProvider
import dev.wuguishifu.tsnet.core.tsnetcore.Tsnetcore
import java.io.File
import java.io.IOException
import java.net.InetSocketAddress
import java.net.Proxy
import java.net.ProxySelector
import java.net.SocketAddress
import java.net.URI
import okhttp3.Authenticator
import okhttp3.Cache
import okhttp3.Credentials
import okhttp3.Interceptor
import okhttp3.OkHttpClient

/** Routes OkHttp clients through the localhost proxy in front of the embedded node. */
object TsnetOkHttp {
  private const val PROXY_AUTHORIZATION = "Proxy-Authorization"

  /**
   * Sends the client's requests through the proxy. `fetch` already does this; use it for the app's
   * own OkHttp clients, or from its own `OkHttpClientFactory`.
   */
  @JvmStatic
  fun configure(builder: OkHttpClient.Builder): OkHttpClient.Builder =
    builder
      .proxySelector(TsnetProxySelector)
      .proxyAuthenticator(tunnelAuthenticator)
      .addNetworkInterceptor(plainHttpAuthenticator)

  /** Makes React Native and Expo build their clients with [configure]. */
  internal fun install(context: Context) {
    // The cache React Native sets up by default. One instance, since two can't share a directory.
    val cache by lazy { Cache(File(context.cacheDir, "http-cache"), 10L * 1024 * 1024) }
    OkHttpClientProvider.setOkHttpClientFactory {
      configure(OkHttpClientProvider.createClientBuilder().cache(cache)).build()
    }
  }

  private fun credentials() = Credentials.basic(Tsnetcore.proxyUsername(), Tsnetcore.proxyPassword())

  /** For https, OkHttp asks this for credentials before it opens the tunnel. */
  private val tunnelAuthenticator = Authenticator { _, response ->
    if (response.request.header(PROXY_AUTHORIZATION) != null) {
      null
    } else {
      response.request.newBuilder().header(PROXY_AUTHORIZATION, credentials()).build()
    }
  }

  /**
   * For plain http the request itself carries the credentials. They're added here, where the route is
   * known, so they can't reach a server that isn't the proxy, and up front, because a body that can
   * only be sent once couldn't follow a 407.
   */
  private val plainHttpAuthenticator = Interceptor { chain ->
    val request = chain.request()
    val proxied = chain.connection()?.route()?.proxy?.type() == Proxy.Type.HTTP
    if (proxied && !request.isHttps) {
      chain.proceed(request.newBuilder().header(PROXY_AUTHORIZATION, credentials()).build())
    } else {
      chain.proceed(request)
    }
  }
}

private object TsnetProxySelector : ProxySelector() {
  private val proxy by lazy {
    Tsnetcore.startProxy()
    listOf(Proxy(Proxy.Type.HTTP, InetSocketAddress("127.0.0.1", Tsnetcore.proxyPort().toInt())))
  }

  override fun select(uri: URI): List<Proxy> =
    when (uri.host) {
      // Servers on the device itself, such as Metro over `adb reverse`.
      "localhost", "127.0.0.1", "[::1]" -> listOf(Proxy.NO_PROXY)
      else -> proxy
    }

  override fun connectFailed(uri: URI, address: SocketAddress, e: IOException) = Unit
}
