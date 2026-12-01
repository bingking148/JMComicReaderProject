class Summary {
  const Summary({
    required this.id,
    required this.title,
    required this.author,
    this.description = '',
    this.tags = const [],
    this.favorites = 0,
    this.pageCount = 0,
    this.downloaded = false,
    this.partial = false,
  });

  final int id;
  final String title;
  final String author;
  final String description;
  final List<String> tags;
  final int favorites;
  final int pageCount;
  final bool downloaded;
  final bool partial;

  Summary copyWith({
    int? favorites,
    List<String>? tags,
    String? author,
    String? description,
    int? pageCount,
    bool? downloaded,
  }) {
    return Summary(
      id: id,
      title: title,
      author: author ?? this.author,
      description: description ?? this.description,
      tags: tags ?? this.tags,
      favorites: favorites ?? this.favorites,
      pageCount: pageCount ?? this.pageCount,
      downloaded: downloaded ?? this.downloaded,
      partial: partial,
    );
  }

  factory Summary.fromJson(Map<String, dynamic> json) {
    return Summary(
      id: asInt(json['id']),
      title: (json['title'] ?? '') as String,
      author: (json['author'] ?? '') as String,
      description: (json['description'] ?? '') as String,
      tags: stringList(json['tags']),
      favorites: asInt(json['favorites']),
      pageCount: asInt(json['pageCount']),
      downloaded: json['downloaded'] == true,
      partial: json['partial'] == true,
    );
  }
}

class ChapterRef {
  const ChapterRef({
    required this.id,
    required this.name,
    required this.sort,
    this.pages = 0,
  });
  final int id;
  final String name;
  final int sort;
  final int pages;

  factory ChapterRef.fromJson(Map<String, dynamic> json) => ChapterRef(
    id: asInt(json['id']),
    name: (json['name'] ?? '') as String,
    sort: asInt(json['sort']),
    pages: asInt(json['pages']),
  );
}

class Album {
  const Album({
    required this.summary,
    this.works = const [],
    this.actors = const [],
    this.chapters = const [],
    this.related = const [],
  });

  final Summary summary;
  final List<String> works;
  final List<String> actors;
  final List<ChapterRef> chapters;
  final List<Summary> related;

  factory Album.fromJson(Map<String, dynamic> json) {
    return Album(
      summary: Summary.fromJson(json),
      works: stringList(json['works']),
      actors: stringList(json['actors']),
      chapters: (json['chapters'] as List<dynamic>? ?? const [])
          .map((e) => ChapterRef.fromJson(e as Map<String, dynamic>))
          .toList(),
      related: (json['related'] as List<dynamic>? ?? const [])
          .map((e) => Summary.fromJson(e as Map<String, dynamic>))
          .toList(),
    );
  }
}

class ShelfCategory {
  const ShelfCategory({required this.id, required this.name});
  final String id;
  final String name;

  factory ShelfCategory.fromJson(Map<String, dynamic> json) => ShelfCategory(
    id: (json['id'] ?? '') as String,
    name: (json['name'] ?? '') as String,
  );
}

class DiscoverFeed {
  const DiscoverFeed({
    this.keywords = const [],
    this.categories = const [],
    this.latest = const [],
    this.mostFavorited = const [],
  });

  final List<String> keywords;
  final List<ShelfCategory> categories;
  final List<Summary> latest;
  final List<Summary> mostFavorited;

  factory DiscoverFeed.fromJson(Map<String, dynamic> json) => DiscoverFeed(
    keywords: stringList(json['keywords']),
    categories: (json['categories'] as List<dynamic>? ?? const [])
        .map((item) => ShelfCategory.fromJson(item as Map<String, dynamic>))
        .toList(),
    latest: (json['latest'] as List<dynamic>? ?? const [])
        .map((item) => Summary.fromJson(item as Map<String, dynamic>))
        .toList(),
    mostFavorited: (json['mostFavorited'] as List<dynamic>? ?? const [])
        .map((item) => Summary.fromJson(item as Map<String, dynamic>))
        .toList(),
  );
}

class SearchResult {
  const SearchResult({
    required this.query,
    required this.page,
    required this.total,
    required this.direct,
    required this.items,
  });

  final String query;
  final int page;
  final int total;
  final bool direct;
  final List<Summary> items;

  factory SearchResult.fromJson(Map<String, dynamic> json) {
    return SearchResult(
      query: (json['query'] ?? '') as String,
      page: asInt(json['page']),
      total: asInt(json['total']),
      direct: json['direct'] == true,
      items: (json['items'] as List<dynamic>? ?? const [])
          .map((e) => Summary.fromJson(e as Map<String, dynamic>))
          .toList(),
    );
  }
}

class Job {
  const Job({
    required this.albumId,
    required this.title,
    required this.status,
    required this.done,
    required this.total,
    required this.message,
    this.error = '',
  });

  final int albumId;
  final String title;
  final String status;
  final int done;
  final int total;
  final String message;
  final String error;

  bool get active => status == 'running' || status == 'queued';
  double get fraction => total <= 0 ? 0 : (done / total).clamp(0, 1);

  /// Progress bar for a download row. Only an in-flight job with no measured
  /// progress keeps moving; canceled, paused, and failed rows stay still.
  double? get track {
    if (active && fraction <= 0) return null;
    return fraction;
  }

  factory Job.fromJson(Map<String, dynamic> json) => Job(
    albumId: asInt(json['albumId']),
    title: (json['title'] ?? '') as String,
    status: (json['status'] ?? '') as String,
    done: asInt(json['done']),
    total: asInt(json['total']),
    message: (json['message'] ?? '') as String,
    error: (json['error'] ?? '') as String,
  );
}

class Comic {
  const Comic({
    required this.id,
    required this.title,
    required this.author,
    this.tags = const [],
    this.pages = 0,
    this.coverPath = '',
    this.dir = '',
    this.downloadTime = '',
    this.lastRead = '',
    this.fileSize = 0,
    this.status = '',
    this.chapterId = '',
    this.page = 1,
    this.localTags = const [],
    this.collections = const [],
    this.finished = false,
  });

  final int id;
  final String title;
  final String author;
  final List<String> tags;
  final int pages;
  final String coverPath;
  final String dir;
  final String downloadTime;
  final String lastRead;
  final int fileSize;
  final String status;
  final String chapterId;
  final int page;
  final List<String> localTags;
  final List<String> collections;
  final bool finished;

  factory Comic.fromJson(Map<String, dynamic> json) => Comic(
    id: asInt(json['id']),
    title: (json['title'] ?? '') as String,
    author: (json['author'] ?? '') as String,
    tags: stringList(json['tags']),
    pages: asInt(json['pages']),
    coverPath: (json['coverPath'] ?? '') as String,
    dir: (json['dir'] ?? '') as String,
    downloadTime: (json['downloadTime'] ?? '') as String,
    lastRead: (json['lastRead'] ?? '') as String,
    fileSize: asInt(json['fileSize']),
    status: (json['status'] ?? '') as String,
    chapterId: (json['chapterId'] ?? '') as String,
    page: asInt(json['page']) == 0 ? 1 : asInt(json['page']),
    localTags: stringList(json['localTags']),
    collections: stringList(json['collections']),
    finished: json['finished'] == true,
  );
}

class ReaderChapter {
  const ReaderChapter({
    required this.id,
    required this.name,
    required this.pages,
  });
  final String id;
  final String name;
  final List<String> pages;

  factory ReaderChapter.fromJson(Map<String, dynamic> json) => ReaderChapter(
    id: '${json['id'] ?? ''}',
    name: (json['name'] ?? '') as String,
    pages: (json['pages'] as List<dynamic>? ?? const [])
        .map((e) => e as String)
        .toList(),
  );
}

class ReaderDoc {
  const ReaderDoc({
    required this.id,
    required this.title,
    required this.chapters,
    required this.chapterId,
    required this.page,
    required this.offset,
    required this.mode,
    required this.fit,
    required this.rtl,
  });

  final int id;
  final String title;
  final List<ReaderChapter> chapters;
  final String chapterId;
  final int page;
  final double offset;
  final String mode;
  final String fit;
  final bool rtl;

  factory ReaderDoc.fromJson(Map<String, dynamic> json) {
    final progress = (json['progress'] as Map<String, dynamic>?) ?? const {};
    return ReaderDoc(
      id: asInt(json['id']),
      title: (json['title'] ?? '') as String,
      chapters: (json['chapters'] as List<dynamic>? ?? const [])
          .map((e) => ReaderChapter.fromJson(e as Map<String, dynamic>))
          .toList(),
      chapterId: '${progress['chapterId'] ?? ''}',
      page: asInt(progress['page']) == 0 ? 1 : asInt(progress['page']),
      offset: (progress['offset'] as num?)?.toDouble() ?? 0,
      mode: (json['mode'] ?? 'smart') as String,
      fit: (json['fit'] ?? 'width') as String,
      rtl: json['rtl'] == true,
    );
  }
}

class Settings {
  const Settings({
    this.apiDomains = const [],
    this.imageDomains = const [],
    this.concurrency = 5,
    this.retry = 5,
    this.appVersion = '',
    this.autoUpdateDomains = true,
    this.ageAccepted = false,
    this.readerMode = 'smart',
    this.fitMode = 'width',
    this.rtl = false,
    this.readerBackground = 'ink',
    this.keepAwake = '',
    this.orientation = 'free',
    this.readerDim = 0,
    this.stripSpeed = 0,
    this.keepScreenOn = true,
    this.httpProxy = '',
    this.updateProxy = '',
    this.wifiOnly = false,
    this.volumeKeys = true,
    this.dataDir = '',
    this.productVersion = '',
  });

  final List<String> apiDomains;
  final List<String> imageDomains;
  final int concurrency;
  final int retry;
  final String appVersion;
  final bool autoUpdateDomains;
  final bool ageAccepted;
  final String readerMode;
  final String fitMode;
  final bool rtl;
  final String readerBackground;
  final String keepAwake;
  final String orientation;
  final double readerDim;
  final double stripSpeed;
  final bool keepScreenOn;
  final String httpProxy;
  final String updateProxy;
  final bool wifiOnly;
  final bool volumeKeys;
  final String dataDir;
  final String productVersion;

  bool get screenStaysOn {
    if (keepAwake == 'off') return false;
    if (keepAwake == 'on') return true;
    return keepScreenOn;
  }

  Settings copyWith({
    List<String>? apiDomains,
    List<String>? imageDomains,
    int? concurrency,
    int? retry,
    bool? autoUpdateDomains,
    bool? ageAccepted,
    String? readerMode,
    String? fitMode,
    bool? rtl,
    String? readerBackground,
    String? keepAwake,
    String? orientation,
    double? readerDim,
    double? stripSpeed,
    bool? keepScreenOn,
    String? httpProxy,
    String? updateProxy,
    bool? wifiOnly,
    bool? volumeKeys,
  }) {
    return Settings(
      apiDomains: apiDomains ?? this.apiDomains,
      imageDomains: imageDomains ?? this.imageDomains,
      concurrency: concurrency ?? this.concurrency,
      retry: retry ?? this.retry,
      appVersion: appVersion,
      autoUpdateDomains: autoUpdateDomains ?? this.autoUpdateDomains,
      ageAccepted: ageAccepted ?? this.ageAccepted,
      readerMode: readerMode ?? this.readerMode,
      fitMode: fitMode ?? this.fitMode,
      rtl: rtl ?? this.rtl,
      readerBackground: readerBackground ?? this.readerBackground,
      keepAwake: keepAwake ?? this.keepAwake,
      orientation: orientation ?? this.orientation,
      readerDim: readerDim ?? this.readerDim,
      stripSpeed: stripSpeed ?? this.stripSpeed,
      keepScreenOn: keepScreenOn ?? this.keepScreenOn,
      httpProxy: httpProxy ?? this.httpProxy,
      updateProxy: updateProxy ?? this.updateProxy,
      wifiOnly: wifiOnly ?? this.wifiOnly,
      volumeKeys: volumeKeys ?? this.volumeKeys,
      dataDir: dataDir,
      productVersion: productVersion,
    );
  }

  factory Settings.fromJson(Map<String, dynamic> json) => Settings(
    apiDomains: stringList(json['apiDomains']),
    imageDomains: stringList(json['imageDomains']),
    concurrency: asInt(json['concurrency']) == 0
        ? 5
        : asInt(json['concurrency']),
    retry: asInt(json['retry']) == 0 ? 5 : asInt(json['retry']),
    appVersion: (json['appVersion'] ?? '') as String,
    autoUpdateDomains: json['autoUpdateDomains'] != false,
    ageAccepted: json['ageAccepted'] == true,
    readerMode: (json['readerMode'] ?? 'smart') as String,
    fitMode: (json['fitMode'] ?? 'width') as String,
    rtl: json['rtl'] == true,
    readerBackground: (json['readerBackground'] ?? 'ink') as String,
    keepAwake: (json['keepAwake'] ?? '') as String,
    orientation: (json['orientation'] ?? 'free') as String,
    readerDim: (json['readerDim'] as num?)?.toDouble() ?? 0,
    stripSpeed: (json['stripSpeed'] as num?)?.toDouble() ?? 0,
    keepScreenOn: json['keepScreenOn'] != false,
    httpProxy: (json['httpProxy'] ?? '') as String,
    updateProxy: (json['updateProxy'] ?? '') as String,
    wifiOnly: json['wifiOnly'] == true,
    volumeKeys: json['volumeKeys'] != false,
    dataDir: (json['dataDir'] ?? '') as String,
    productVersion: (json['productVersion'] ?? '') as String,
  );

  Map<String, dynamic> toJson() => {
    'apiDomains': apiDomains,
    'imageDomains': imageDomains,
    'concurrency': concurrency,
    'retry': retry,
    'appVersion': appVersion,
    'autoUpdateDomains': autoUpdateDomains,
    'ageAccepted': ageAccepted,
    'readerMode': readerMode,
    'fitMode': fitMode,
    'rtl': rtl,
    'readerBackground': readerBackground,
    'keepAwake': keepAwake,
    'orientation': orientation,
    'readerDim': readerDim,
    'stripSpeed': stripSpeed,
    'keepScreenOn': keepScreenOn,
    'httpProxy': httpProxy,
    'updateProxy': updateProxy,
    'wifiOnly': wifiOnly,
    'volumeKeys': volumeKeys,
    'dataDir': dataDir,
    'productVersion': productVersion,
  };
}

class StorageUse {
  const StorageUse({
    this.libraryBytes = 0,
    this.cacheBytes = 0,
    this.comicsDir = '',
    this.dataDir = '',
  });

  final int libraryBytes;
  final int cacheBytes;
  final String comicsDir;
  final String dataDir;

  factory StorageUse.fromJson(Map<String, dynamic> json) => StorageUse(
    libraryBytes: asInt(json['libraryBytes']),
    cacheBytes: asInt(json['cacheBytes']),
    comicsDir: (json['comicsDir'] ?? '') as String,
    dataDir: (json['dataDir'] ?? '') as String,
  );
}

class ImportReport {
  const ImportReport({
    this.imported = 0,
    this.merged = 0,
    this.skipped = 0,
    this.failed = 0,
    this.lines = const [],
  });

  final int imported;
  final int merged;
  final int skipped;
  final int failed;
  final List<String> lines;

  String get summary {
    final parts = <String>[
      if (imported > 0) '导入 $imported 本',
      if (merged > 0) '补充 $merged 本',
      if (skipped > 0) '跳过 $skipped 本',
      if (failed > 0) '失败 $failed 本',
    ];
    if (parts.isEmpty) return '没有变化';
    return parts.join('，');
  }

  factory ImportReport.fromJson(Map<String, dynamic> json) {
    final items = (json['items'] as List<dynamic>? ?? const []);
    return ImportReport(
      imported: asInt(json['imported']),
      merged: asInt(json['merged']),
      skipped: asInt(json['skipped']),
      failed: asInt(json['failed']),
      lines: [
        for (final item in items)
          if (item is Map<String, dynamic>)
            '${item['title'] ?? item['id']}：${item['detail'] ?? item['action'] ?? ''}',
      ],
    );
  }
}

class DataRootChange {
  const DataRootChange({
    this.oldPath = '',
    this.newPath = '',
    this.error = '',
    this.moved = false,
    this.restart = false,
  });

  final String oldPath;
  final String newPath;
  final String error;
  final bool moved;
  final bool restart;

  factory DataRootChange.fromJson(Map<String, dynamic> json) => DataRootChange(
    oldPath: (json['oldPath'] ?? '') as String,
    newPath: (json['newPath'] ?? '') as String,
    error: (json['error'] ?? '') as String,
    moved: json['moved'] == true,
    restart: json['restart'] == true,
  );
}

int asInt(Object? value) {
  if (value is int) return value;
  if (value is num) return value.toInt();
  if (value is String) return int.tryParse(value) ?? 0;
  return 0;
}

List<String> stringList(Object? value) {
  if (value is List) {
    return value.map((e) => '$e').where((e) => e.isNotEmpty).toList();
  }
  return const [];
}

int? parseJmId(String query) {
  final match = RegExp(r'^(?:JM|jm)?(\d+)$').firstMatch(query.trim());
  if (match == null) return null;
  final id = int.tryParse(match.group(1)!);
  if (id == null || id <= 0) return null;
  return id;
}

String compactCount(int n) {
  if (n >= 100000000) return '${(n / 100000000).toStringAsFixed(1)}亿';
  if (n >= 10000) {
    final digits = n >= 100000 ? 0 : 1;
    return '${(n / 10000).toStringAsFixed(digits)}万';
  }
  return '$n';
}

String formatBytes(int bytes) {
  if (bytes < 1024) return '$bytes B';
  if (bytes < 1024 * 1024) return '${(bytes / 1024).toStringAsFixed(1)} KB';
  if (bytes < 1024 * 1024 * 1024) {
    return '${(bytes / (1024 * 1024)).toStringAsFixed(1)} MB';
  }
  return '${(bytes / (1024 * 1024 * 1024)).toStringAsFixed(2)} GB';
}

String readingPlace(int page) => '第 $page 页';

String readingDuration(int seconds) {
  if (seconds < 60) return '$seconds 秒';
  final minutes = seconds ~/ 60;
  if (minutes < 60) return '$minutes 分钟';
  final hours = minutes ~/ 60;
  final rest = minutes % 60;
  if (rest == 0) return '$hours 小时';
  return '$hours 小时 $rest 分钟';
}

class HistoryEntry {
  const HistoryEntry({
    required this.albumId,
    required this.title,
    this.author = '',
    this.chapterId = '',
    this.page = 1,
    this.offset = 0,
    this.openedAt = '',
    this.finished = false,
    this.coverPath = '',
  });

  final int albumId;
  final String title;
  final String author;
  final String chapterId;
  final int page;
  final double offset;
  final String openedAt;
  final bool finished;
  final String coverPath;

  factory HistoryEntry.fromJson(Map<String, dynamic> json) => HistoryEntry(
    albumId: asInt(json['albumId']),
    title: (json['title'] ?? '') as String,
    author: (json['author'] ?? '') as String,
    chapterId: '${json['chapterId'] ?? ''}',
    page: asInt(json['page']) == 0 ? 1 : asInt(json['page']),
    offset: (json['offset'] as num?)?.toDouble() ?? 0,
    openedAt: (json['openedAt'] ?? '') as String,
    finished: json['finished'] == true,
    coverPath: (json['coverPath'] ?? '') as String,
  );
}

class ReadingStats {
  const ReadingStats({
    this.finished = 0,
    this.pagesRead = 0,
    this.seconds = 0,
    this.opened = 0,
    this.windowDays = 7,
    this.windowPages = 0,
    this.windowSeconds = 0,
    this.windowFinished = 0,
  });

  final int finished;
  final int pagesRead;
  final int seconds;
  final int opened;
  final int windowDays;
  final int windowPages;
  final int windowSeconds;
  final int windowFinished;

  factory ReadingStats.fromJson(Map<String, dynamic> json) => ReadingStats(
    finished: asInt(json['finished']),
    pagesRead: asInt(json['pagesRead']),
    seconds: asInt(json['seconds']),
    opened: asInt(json['opened']),
    windowDays: asInt(json['windowDays']) == 0 ? 7 : asInt(json['windowDays']),
    windowPages: asInt(json['windowPages']),
    windowSeconds: asInt(json['windowSeconds']),
    windowFinished: asInt(json['windowFinished']),
  );
}

class TagCount {
  const TagCount({required this.tag, required this.count});
  final String tag;
  final int count;

  factory TagCount.fromJson(Map<String, dynamic> json) =>
      TagCount(tag: (json['tag'] ?? '') as String, count: asInt(json['count']));
}

class Shelf {
  const Shelf({required this.id, required this.name, this.albumIds = const []});
  final int id;
  final String name;
  final List<int> albumIds;

  factory Shelf.fromJson(Map<String, dynamic> json) => Shelf(
    id: asInt(json['id']),
    name: (json['name'] ?? '') as String,
    albumIds: (json['albumIds'] as List<dynamic>? ?? const []).map(asInt).toList(),
  );
}

class UpdateReport {
  const UpdateReport({
    required this.albumId,
    this.title = '',
    this.localChapters = 0,
    this.remoteChapters = 0,
    this.newChapters = const [],
    this.missingPages = 0,
    this.hasUpdate = false,
    this.error = '',
  });

  final int albumId;
  final String title;
  final int localChapters;
  final int remoteChapters;
  final List<String> newChapters;
  final int missingPages;
  final bool hasUpdate;
  final String error;

  factory UpdateReport.fromJson(Map<String, dynamic> json) => UpdateReport(
    albumId: asInt(json['albumId']),
    title: (json['title'] ?? '') as String,
    localChapters: asInt(json['localChapters']),
    remoteChapters: asInt(json['remoteChapters']),
    newChapters: stringList(json['newChapters']),
    missingPages: asInt(json['missingPages']),
    hasUpdate: json['hasUpdate'] == true,
    error: (json['error'] ?? '') as String,
  );
}

class DownloadBatch {
  const DownloadBatch({this.items = const [], this.skipped = const []});
  final List<Job> items;
  final List<int> skipped;

  factory DownloadBatch.fromJson(Map<String, dynamic> json) => DownloadBatch(
    items: (json['items'] as List<dynamic>? ?? const [])
        .map((e) => Job.fromJson(e as Map<String, dynamic>))
        .toList(),
    skipped: (json['skipped'] as List<dynamic>? ?? const []).map(asInt).toList(),
  );
}

class ReleaseAsset {
  const ReleaseAsset({required this.name, required this.url, this.size = 0});
  final String name;
  final String url;
  final int size;

  factory ReleaseAsset.fromJson(Map<String, dynamic> json) => ReleaseAsset(
    name: (json['name'] ?? '') as String,
    url: (json['url'] ?? '') as String,
    size: asInt(json['size']),
  );
}

class AppRelease {
  const AppRelease({
    this.current = '',
    this.latest = '',
    this.url = '',
    this.notes = '',
    this.available = false,
    this.assets = const [],
  });

  final String current;
  final String latest;
  final String url;
  final String notes;
  final bool available;
  final List<ReleaseAsset> assets;

  factory AppRelease.fromJson(Map<String, dynamic> json) => AppRelease(
    current: (json['current'] ?? '') as String,
    latest: (json['latest'] ?? '') as String,
    url: (json['url'] ?? '') as String,
    notes: (json['notes'] ?? '') as String,
    available: json['available'] == true,
    assets: (json['assets'] as List<dynamic>? ?? const [])
        .whereType<Map<String, dynamic>>()
        .map(ReleaseAsset.fromJson)
        .where((asset) => asset.url.isNotEmpty)
        .toList(),
  );
}

/// Picks the installer for this device from a release. android and windows
/// prefer their own package; anything else uses the first file.
ReleaseAsset? pickUpdateAsset(List<ReleaseAsset> assets, String platform) {
  bool isApk(ReleaseAsset asset) => asset.name.toLowerCase().endsWith('.apk');
  bool isExe(ReleaseAsset asset) => asset.name.toLowerCase().endsWith('.exe');
  ReleaseAsset? first(bool Function(ReleaseAsset asset) test) {
    for (final asset in assets) {
      if (test(asset)) return asset;
    }
    return null;
  }

  if (platform == 'android') {
    return first((asset) => isApk(asset) && asset.name.toLowerCase().contains('arm64')) ?? first(isApk);
  }
  if (platform == 'windows') return first(isExe);
  if (assets.isEmpty) return null;
  return assets.first;
}

class SavedUpdate {
  const SavedUpdate({
    this.running = false,
    this.finished = false,
    this.path = '',
    this.name = '',
    this.bytes = 0,
    this.message = '',
    this.error = '',
  });

  final bool running;
  final bool finished;
  final String path;
  final String name;
  final int bytes;
  final String message;
  final String error;

  factory SavedUpdate.fromJson(Map<String, dynamic> json) => SavedUpdate(
    running: json['running'] == true,
    finished: json['finished'] == true,
    path: (json['path'] ?? '') as String,
    name: (json['name'] ?? '') as String,
    bytes: asInt(json['bytes']),
    message: (json['message'] ?? '') as String,
    error: (json['error'] ?? '') as String,
  );
}

class SyncOffer {
  const SyncOffer({
    this.active = false,
    this.code = '',
    this.port = 0,
    this.hosts = const [],
    this.expiresAt = '',
    this.payload = '',
    this.qr = '',
  });

  final bool active;
  final String code;
  final int port;
  final List<String> hosts;
  final String expiresAt;
  final String payload;
  final String qr;

  factory SyncOffer.fromJson(Map<String, dynamic> json) => SyncOffer(
    active: json['active'] == true,
    code: (json['code'] ?? '') as String,
    port: asInt(json['port']),
    hosts: stringList(json['hosts']),
    expiresAt: (json['expiresAt'] ?? '') as String,
    payload: (json['payload'] ?? '') as String,
    qr: (json['qr'] ?? '') as String,
  );
}

class SyncPull {
  const SyncPull({
    this.running = false,
    this.done = 0,
    this.total = 0,
    this.added = 0,
    this.updated = 0,
    this.message = '',
    this.error = '',
    this.finished = false,
  });

  final bool running;
  final int done;
  final int total;
  final int added;
  final int updated;
  final String message;
  final String error;
  final bool finished;

  factory SyncPull.fromJson(Map<String, dynamic> json) => SyncPull(
    running: json['running'] == true,
    done: asInt(json['done']),
    total: asInt(json['total']),
    added: asInt(json['added']),
    updated: asInt(json['updated']),
    message: (json['message'] ?? '') as String,
    error: (json['error'] ?? '') as String,
    finished: json['finished'] == true,
  );
}

/// Parses a pairing card. Both `jmcomic://sync?host=&port=&code=` and
/// `jmcomic://192.168.1.8:43123?code=246810` are accepted.
SyncOffer? parseSyncPayload(String raw) {
  final text = raw.trim();
  final uri = Uri.tryParse(text);
  final code = uri?.queryParameters['code'] ?? '';
  if (uri == null || code.isEmpty) return null;
  final queryHost = uri.queryParameters['host'] ?? '';
  final host = queryHost.isNotEmpty ? queryHost : uri.host;
  final queryPort = int.tryParse(uri.queryParameters['port'] ?? '');
  final port = queryPort ?? (uri.hasPort ? uri.port : 0);
  if (host.isEmpty || port <= 0) return null;
  return SyncOffer(active: true, code: code, port: port, hosts: [host], payload: text);
}
