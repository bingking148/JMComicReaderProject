import 'dart:convert';

import 'package:http/http.dart' as http;

import 'models.dart';

class EngineException implements Exception {
  EngineException(this.message);
  final String message;
  @override
  String toString() => message;
}

class EngineClient {
  EngineClient({required this.base, required this.token, http.Client? httpClient})
      : _http = httpClient ?? http.Client();

  final String base;
  final String token;
  final http.Client _http;

  Map<String, String> get headers => {
        'X-Engine-Token': token,
        'Content-Type': 'application/json',
      };

  String coverUrl(int id) => '$base/v1/covers/$id';

  Future<Settings> settings() async => Settings.fromJson(await _send('GET', '/v1/settings'));

  Future<Settings> updateSettings(Settings settings) async {
    return Settings.fromJson(await _send('PUT', '/v1/settings', settings.toJson()));
  }

  Future<Settings> refreshDomains() async {
    return Settings.fromJson(await _send('POST', '/v1/settings/domains/refresh', const {}));
  }

  Future<SearchResult> search(String query, {int page = 1, String order = 'mr', String time = 'a'}) async {
    return SearchResult.fromJson(await _send('POST', '/v1/search', {
      'query': query,
      'page': page,
      'order': order,
      'time': time,
    }));
  }

  Future<SearchResult> browse({String category = '0', int page = 1, String order = 'mr', String time = 'a'}) async {
    return SearchResult.fromJson(await _send('POST', '/v1/browse', {
      'category': category,
      'page': page,
      'order': order,
      'time': time,
    }));
  }

  Future<DiscoverFeed> discover() async => DiscoverFeed.fromJson(await _send('GET', '/v1/discover'));

  Future<Map<int, Summary>> enrich(List<int> ids) async {
    if (ids.isEmpty) return const {};
    final body = await _send('POST', '/v1/search/enrich', {'ids': ids});
    final raw = (body['items'] as Map<String, dynamic>? ?? const {});
    return raw.map((key, value) => MapEntry(int.parse(key), Summary.fromJson(value as Map<String, dynamic>)));
  }

  Future<List<String>> recentSearches() async {
    final body = await _send('GET', '/v1/history/search');
    return stringList(body['items']);
  }

  Future<Album> album(int id) async => Album.fromJson(await _send('GET', '/v1/albums/$id'));

  Future<Job> startDownload(int id, {bool restart = false}) async {
    return Job.fromJson(await _send('POST', '/v1/downloads', {'albumId': id, 'restart': restart}));
  }

  Future<List<Job>> downloads() async {
    final body = await _send('GET', '/v1/downloads');
    return (body['items'] as List<dynamic>? ?? const []).map((e) => Job.fromJson(e as Map<String, dynamic>)).toList();
  }

  Future<void> pause(int id) => _send('POST', '/v1/downloads/$id/pause', const {});
  Future<void> resume(int id) => _send('POST', '/v1/downloads/$id/resume', const {});
  Future<void> cancel(int id) => _send('DELETE', '/v1/downloads/$id');

  Future<DownloadBatch> enqueue(List<int> ids) async {
    return DownloadBatch.fromJson(await _send('POST', '/v1/downloads/batch', {'albumIds': ids}));
  }

  Future<List<Job>> reorder(List<int> ids) async {
    final body = await _send('POST', '/v1/downloads/order', {'ids': ids});
    return (body['items'] as List<dynamic>? ?? const []).map((e) => Job.fromJson(e as Map<String, dynamic>)).toList();
  }

  Future<void> pauseAll() => _send('POST', '/v1/downloads/pause-all', const {});
  Future<void> resumeAll() => _send('POST', '/v1/downloads/resume-all', const {});
  Future<void> setNetwork({required bool wifiOnly, required bool onWifi}) {
    return _send('POST', '/v1/downloads/network', {'wifiOnly': wifiOnly, 'onWifi': onWifi});
  }

  Future<List<Comic>> library({String tag = '', String collection = ''}) async {
    final query = <String, String>{
      if (tag.isNotEmpty) 'tag': tag,
      if (collection.isNotEmpty) 'collection': collection,
    };
    final path = query.isEmpty ? '/v1/library' : '/v1/library?${Uri(queryParameters: query).query}';
    final body = await _send('GET', path);
    return (body['items'] as List<dynamic>? ?? const []).map((e) => Comic.fromJson(e as Map<String, dynamic>)).toList();
  }

  Future<void> deleteComic(int id) => _send('DELETE', '/v1/library/$id');

  Future<ReaderDoc> reader(int id) async => ReaderDoc.fromJson(await _send('GET', '/v1/library/$id/reader'));

  Future<HistoryEntry?> continueReading() async {
    final body = await _send('GET', '/v1/reading/continue');
    if (body['ok'] != true || body['item'] is! Map<String, dynamic>) return null;
    return HistoryEntry.fromJson(body['item'] as Map<String, dynamic>);
  }

  Future<List<HistoryEntry>> readingHistory() async {
    final body = await _send('GET', '/v1/reading/history');
    return (body['items'] as List<dynamic>? ?? const [])
        .map((e) => HistoryEntry.fromJson(e as Map<String, dynamic>))
        .toList();
  }

  Future<ReadingStats> readingStats() async => ReadingStats.fromJson(await _send('GET', '/v1/reading/stats'));

  Future<List<Comic>> similar() async {
    final body = await _send('GET', '/v1/discover/similar');
    return (body['items'] as List<dynamic>? ?? const []).map((e) => Comic.fromJson(e as Map<String, dynamic>)).toList();
  }

  Future<Comic> randomBook() async => Comic.fromJson(await _send('GET', '/v1/discover/random'));

  Future<List<UpdateReport>> checkUpdates(List<int> ids) async {
    final body = await _send('POST', '/v1/library/updates', {'ids': ids});
    return (body['items'] as List<dynamic>? ?? const [])
        .map((e) => UpdateReport.fromJson(e as Map<String, dynamic>))
        .toList();
  }

  Future<Job> updateBook(int id) async => Job.fromJson(await _send('POST', '/v1/library/$id/update', const {}));

  Future<void> setTags(int id, List<String> tags) => _send('PUT', '/v1/library/$id/tags', {'tags': tags});

  Future<List<TagCount>> tags() async {
    final body = await _send('GET', '/v1/tags');
    return (body['items'] as List<dynamic>? ?? const []).map((e) => TagCount.fromJson(e as Map<String, dynamic>)).toList();
  }

  Future<List<Shelf>> collections() async {
    final body = await _send('GET', '/v1/collections');
    return (body['items'] as List<dynamic>? ?? const []).map((e) => Shelf.fromJson(e as Map<String, dynamic>)).toList();
  }

  Future<Shelf> createCollection(String name) async => Shelf.fromJson(await _send('POST', '/v1/collections', {'name': name}));

  Future<void> deleteCollection(int id) => _send('DELETE', '/v1/collections/$id');

  Future<void> addToCollection(int id, int albumId) =>
      _send('POST', '/v1/collections/$id/items', {'albumId': albumId});

  Future<void> removeFromCollection(int id, int albumId) => _send('DELETE', '/v1/collections/$id/items/$albumId');

  Future<AppRelease> appUpdate() async => AppRelease.fromJson(await _send('GET', '/v1/app/update'));

  Future<SavedUpdate> downloadUpdate(String url, String name) async {
    await _send('POST', '/v1/app/update/download', {'url': url, 'name': name});
    for (var i = 0; i < 600; i++) {
      final status = SavedUpdate.fromJson(await _send('GET', '/v1/app/update/download'));
      if (status.finished) {
        if (status.error.isNotEmpty) throw EngineException(status.error);
        return status;
      }
      await Future<void>.delayed(const Duration(milliseconds: 300));
    }
    throw EngineException('下载安装包超时');
  }

  Future<SyncOffer> startSync() async => SyncOffer.fromJson(await _send('POST', '/v1/sync/start', const {}));

  Future<void> stopSync() => _send('POST', '/v1/sync/stop', const {});

  Future<SyncOffer> syncStatus() async => SyncOffer.fromJson(await _send('GET', '/v1/sync'));

  Future<SyncPull> startPull({required String host, required int port, required String code}) async {
    return SyncPull.fromJson(await _send('POST', '/v1/sync/pull', {'host': host, 'port': port, 'code': code}));
  }

  Future<SyncPull> pullStatus() async => SyncPull.fromJson(await _send('GET', '/v1/sync/pull'));

  Future<void> saveProgress(int id, String chapterId, int page, double offset) {
    return _send('PUT', '/v1/library/$id/progress', {
      'chapterId': chapterId,
      'page': page,
      'offset': offset,
    });
  }

  Future<int> rescan() async {
    final body = await _send('POST', '/v1/library/rescan', const {});
    return asInt(body['imported']);
  }

  Future<ImportReport> importPath(String path) async {
    return ImportReport.fromJson(await _send('POST', '/v1/library/import', {'path': path}));
  }

  Future<StorageUse> storage() async => StorageUse.fromJson(await _send('GET', '/v1/storage'));

  Future<int> cacheBytes() async {
    final body = await _send('GET', '/v1/cache');
    return asInt(body['bytes']);
  }

  Future<void> clearCache() => _send('POST', '/v1/cache/clear', const {});

  Future<DataRootChange> relocateData(String path, {required bool move}) async {
    final uri = Uri.parse('$base/v1/data-root');
    final response = await _http.post(
      uri,
      headers: headers,
      body: jsonEncode({'path': path, 'mode': move ? 'move' : 'switch'}),
    );
    final decoded = response.body.isEmpty ? <String, dynamic>{} : jsonDecode(response.body);
    if (decoded is! Map<String, dynamic>) {
      throw EngineException('引擎返回了无法识别的数据');
    }
    final change = DataRootChange.fromJson(decoded);
    if (response.statusCode >= 400 && !change.restart) {
      throw EngineException((decoded['error'] as String?) ?? '没能更改数据目录');
    }
    return change;
  }

  Future<Map<String, dynamic>> _send(String method, String path, [Object? body]) async {
    final uri = Uri.parse('$base$path');
    late http.Response response;
    try {
      switch (method) {
        case 'GET':
          response = await _http.get(uri, headers: headers);
        case 'POST':
          response = await _http.post(uri, headers: headers, body: jsonEncode(body ?? const {}));
        case 'PUT':
          response = await _http.put(uri, headers: headers, body: jsonEncode(body ?? const {}));
        case 'DELETE':
          response = await _http.delete(uri, headers: headers);
        default:
          throw EngineException('不支持的方法');
      }
    } catch (err) {
      if (err is EngineException) rethrow;
      throw EngineException('无法连接本地引擎');
    }
    final decoded = response.body.isEmpty ? <String, dynamic>{} : jsonDecode(response.body);
    if (decoded is! Map<String, dynamic>) {
      throw EngineException('引擎返回了无法识别的数据');
    }
    if (response.statusCode >= 400) {
      throw EngineException((decoded['error'] as String?) ?? '请求失败');
    }
    return decoded;
  }
}
