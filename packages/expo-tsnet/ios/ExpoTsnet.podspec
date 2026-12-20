require 'json'

package = JSON.parse(File.read(File.join(__dir__, '..', 'package.json')))

Pod::Spec.new do |s|
  s.name           = 'ExpoTsnet'
  s.version        = package['version']
  s.summary        = package['description']
  s.license        = package['license']
  s.author         = package['author']
  s.homepage       = package['homepage']
  s.platforms      = { :ios => '16.4' }
  s.source         = { git: 'https://github.com/wuguishifu/expo-tsnet.git' }
  s.static_framework = true

  s.dependency 'ExpoModulesCore'
  s.dependency 'React-RCTNetwork'

  # Built from go/ by `nx build-ios expo-tsnet`.
  s.vendored_frameworks = 'TsnetCore.xcframework'
  # Go's DNS resolver.
  s.libraries = 'resolv'

  s.pod_target_xcconfig = {
    'DEFINES_MODULE' => 'YES',
  }

  s.source_files = '*.swift'
end
