// swift-tools-version: 6.2
import PackageDescription

// Expo's SwiftPM plugin builds this manifest through a symlink at `direct/@wuguishifu/expo-tsnet` in
// the app's generated files, and generates ExpoModulesCoreHeaders in `direct/`.
let package = Package(
  name: "expo-tsnet",
  platforms: [.iOS("16.4")],
  products: [
    .library(name: "ExpoTsnet", targets: ["ExpoTsnet"]),
    // For modules wrapping an app's own Go packages, which are built into it.
    .library(name: "TsnetCore", targets: ["TsnetCore"]),
  ],
  dependencies: [
    .package(path: "../../ExpoModulesCoreHeaders")
  ],
  targets: [
    .target(
      name: "ExpoTsnet",
      dependencies: [
        "TsnetCore",
        .product(name: "ExpoModulesCoreHeaders", package: "ExpoModulesCoreHeaders"),
      ],
      path: "ios",
      exclude: ["ExpoTsnet.podspec", "TsnetCore.xcframework"],
      // Go's DNS resolver.
      linkerSettings: [.linkedLibrary("resolv")]
    ),
    // Built from go/ by `nx build-ios expo-tsnet`.
    .binaryTarget(name: "TsnetCore", path: "ios/TsnetCore.xcframework"),
  ],
  swiftLanguageModes: [.v5]
)
