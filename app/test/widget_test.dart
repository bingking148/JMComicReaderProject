import 'package:flutter_test/flutter_test.dart';
import 'package:jm_comic_reader/engine/models.dart';
import 'package:jm_comic_reader/reader/policy.dart';

void main() {
  test('mode names round-trip', () {
    expect(readModeFromName(readModeName(ReadMode.spread)), ReadMode.spread);
    expect(fitModeFromName('contain'), FitMode.contain);
  });

  test('a canceled download with no finished pages does not stay indeterminate', () {
    const canceled = Job(
      albumId: 1,
      title: '国漫世界',
      status: 'canceled',
      done: 0,
      total: 953,
      message: '已取消',
    );
    expect(canceled.active, isFalse);
    expect(canceled.track, 0);

    const preparing = Job(albumId: 1, title: '国漫世界', status: 'running', done: 0, total: 0, message: '正在准备');
    expect(preparing.track, isNull);
  });

  test('a Wi-Fi hold does not look like an active download', () {
    const held = Job(albumId: 4, title: '等待', status: 'held', done: 3, total: 10, message: '等待 Wi-Fi');
    expect(held.active, isFalse);
    expect(held.track, 0.3);
  });

  test('settings keep Wi-Fi and volume preferences', () {
    final settings = Settings.fromJson({
      'wifiOnly': true,
      'volumeKeys': false,
      'keepScreenOn': false,
      'keepAwake': 'off',
    });
    expect(settings.wifiOnly, isTrue);
    expect(settings.volumeKeys, isFalse);
    expect(settings.screenStaysOn, isFalse);
    expect(settings.toJson()['wifiOnly'], isTrue);
    expect(settings.toJson()['volumeKeys'], isFalse);
    expect(readingPlace(12), '第 12 页');
    expect(readingDuration(90), '1 分钟');
  });

  test('a pasted pairing card keeps the LAN address', () {
    final offer = parseSyncPayload('jmcomic://sync?host=192.168.1.8&port=43123&code=246810');
    expect(offer, isNotNull);
    expect(offer!.hosts, ['192.168.1.8']);
    expect(offer.port, 43123);
    expect(offer.code, '246810');
    expect(parseSyncPayload('https://example.com/sync'), isNull);
  });
}
