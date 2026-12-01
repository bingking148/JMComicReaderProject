import 'dart:io';

import 'package:flutter/services.dart';

/// Reports whether the current network should be treated as unmetered.
/// Desktop builds do not inspect the link and report true.
class DeviceNetwork {
  static const _channel = MethodChannel('jmcomic/engine');

  static Future<bool> unmetered() async {
    if (!Platform.isAndroid) return true;
    try {
      final value = await _channel.invokeMethod<bool>('unmetered');
      return value == true;
    } catch (_) {
      return true;
    }
  }
}
