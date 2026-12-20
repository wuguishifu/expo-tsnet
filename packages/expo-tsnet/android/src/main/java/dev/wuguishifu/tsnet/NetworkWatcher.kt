package dev.wuguishifu.tsnet

import android.content.Context
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import dev.wuguishifu.tsnet.core.tsnetcore.InterfaceProvider
import dev.wuguishifu.tsnet.core.tsnetcore.Tsnetcore
import java.net.NetworkInterface

/** Tells the node about the device's networks, which Android doesn't let Go find out for itself. */
internal object NetworkWatcher {
  private var watching = false

  @Synchronized
  fun start(context: Context) {
    if (watching) {
      return
    }
    watching = true
    Tsnetcore.setInterfaceProvider(Interfaces)
    context.getSystemService(ConnectivityManager::class.java).registerDefaultNetworkCallback(
      object : ConnectivityManager.NetworkCallback() {
        override fun onLinkPropertiesChanged(network: Network, properties: LinkProperties) =
          changed(properties.interfaceName.orEmpty())

        override fun onLost(network: Network) = changed("")
      },
    )
  }

  private fun changed(defaultInterface: String) {
    Tsnetcore.setDefaultRoute(defaultInterface)
    Tsnetcore.networkChanged()
  }

  private object Interfaces : InterfaceProvider {
    override fun interfaces(): String =
      NetworkInterface.getNetworkInterfaces()?.toList().orEmpty().mapNotNull(::describe).joinToString("\n")

    private fun describe(network: NetworkInterface): String? =
      // Interfaces can disappear while they're being read.
      runCatching {
        val addresses = network.interfaceAddresses.joinToString(",") {
          "${it.address.hostAddress?.substringBefore('%')}/${it.networkPrefixLength}"
        }
        listOf(
          network.name,
          network.index,
          network.mtu,
          flag(network.isUp),
          flag(network.isLoopback),
          flag(network.isPointToPoint),
          flag(network.supportsMulticast()),
          addresses,
        ).joinToString("|")
      }.getOrNull()

    private fun flag(value: Boolean) = if (value) "1" else "0"
  }
}
