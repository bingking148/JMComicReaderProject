import 'package:flutter/material.dart';

import '../engine/client.dart';
import '../engine/models.dart';
import '../reader/reader_screen.dart';
import '../session.dart';
import '../theme.dart';
import 'detail.dart';
import 'stats.dart';
import 'widgets.dart';

class LibraryPage extends StatefulWidget {
  const LibraryPage({super.key});

  @override
  State<LibraryPage> createState() => _LibraryPageState();
}

class _LibraryPageState extends State<LibraryPage> {
  List<Comic> _items = const [];
  List<TagCount> _tags = const [];
  List<Shelf> _shelves = const [];
  String _tag = '';
  String _shelf = '';
  bool _loading = true;
  bool _checking = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _load());
  }

  Future<void> _load() async {
    final api = SessionScope.of(context).api;
    try {
      final results = await Future.wait<Object>([
        api.library(tag: _tag, collection: _shelf),
        api.tags(),
        api.collections(),
      ]);
      if (!mounted) return;
      setState(() {
        _items = results[0] as List<Comic>;
        _tags = results[1] as List<TagCount>;
        _shelves = results[2] as List<Shelf>;
        _loading = false;
        _error = null;
      });
    } on EngineException catch (err) {
      if (!mounted) return;
      setState(() {
        _error = err.message;
        _loading = false;
      });
    }
  }

  Future<void> _delete(Comic comic) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('从书架移除'),
        content: Text('删除《${comic.title}》的本地文件。这个操作不能撤销。'),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context, false), child: const Text('留下')),
          TextButton(onPressed: () => Navigator.pop(context, true), child: const Text('删除')),
        ],
      ),
    );
    if (ok != true || !mounted) return;
    await SessionScope.of(context).api.deleteComic(comic.id);
    await _load();
  }

  Future<void> _check({List<int> ids = const []}) async {
    setState(() => _checking = true);
    final api = SessionScope.of(context).api;
    final session = SessionScope.of(context);
    try {
      final reports = await api.checkUpdates(ids);
      if (!mounted) return;
      final updates = reports.where((item) => item.hasUpdate).toList();
      await showDialog<void>(
        context: context,
        builder: (context) => AlertDialog(
          title: const Text('检查更新'),
          content: SizedBox(
            width: 420,
            child: updates.isEmpty
                ? const Text('没有新的章节或页面。')
                : Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      for (final item in updates.take(8))
                        Padding(
                          padding: const EdgeInsets.only(bottom: 6),
                          child: Text('《${item.title}》${item.newChapters.isEmpty ? '' : ' ${item.newChapters.join('、')}'}，缺 ${item.missingPages} 页'),
                        ),
                      if (updates.length > 8) Text('还有 ${updates.length - 8} 本'),
                    ],
                  ),
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(context), child: const Text('关闭')),
            if (updates.isNotEmpty)
              TextButton(
                onPressed: () async {
                  Navigator.pop(context);
                  for (final item in updates) {
                    await api.updateBook(item.albumId);
                  }
                  await session.refreshJobs();
                },
                child: const Text('只下新的'),
              ),
          ],
        ),
      );
    } on EngineException catch (err) {
      if (!mounted) return;
      setState(() => _error = err.message);
    } finally {
      if (mounted) setState(() => _checking = false);
    }
  }

  Future<void> _editTags(Comic comic) async {
    final controller = TextEditingController(text: comic.localTags.join(' '));
    final saved = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('本地标签'),
        content: TextField(controller: controller, decoration: const InputDecoration(hintText: '用空格分开，只存在这台设备上')),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context, false), child: const Text('取消')),
          TextButton(onPressed: () => Navigator.pop(context, true), child: const Text('保存')),
        ],
      ),
    );
    final tags = controller.text.split(RegExp(r'\s+')).where((item) => item.isNotEmpty).toList();
    controller.dispose();
    if (saved != true || !mounted) return;
    await SessionScope.of(context).api.setTags(comic.id, tags);
    await _load();
  }

  Future<void> _assignShelf(Comic comic) async {
    final name = TextEditingController();
    final choice = await showDialog<String>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('放到书架'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            for (final shelf in _shelves)
              ListTile(
                title: Text(shelf.name),
                onTap: () => Navigator.pop(context, 'id:${shelf.id}'),
              ),
            TextField(controller: name, decoration: const InputDecoration(hintText: '新书架的名字')),
          ],
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context), child: const Text('取消')),
          TextButton(onPressed: () => Navigator.pop(context, 'new:${name.text}'), child: const Text('新建并加入')),
        ],
      ),
    );
    final created = name.text.trim();
    name.dispose();
    if (choice == null || !mounted) return;
    final api = SessionScope.of(context).api;
    if (choice.startsWith('id:')) {
      await api.addToCollection(int.parse(choice.substring(3)), comic.id);
    } else if (created.isNotEmpty) {
      final shelf = await api.createCollection(created);
      await api.addToCollection(shelf.id, comic.id);
    }
    await _load();
  }

  void _open(Comic comic) {
    if (comic.pages > 0) {
      Navigator.of(context).push(MaterialPageRoute(
        builder: (_) => ReaderScreen(albumId: comic.id, initialChapterId: comic.chapterId),
      ));
      return;
    }
    Navigator.of(context).push(MaterialPageRoute(builder: (_) => DetailPage(id: comic.id)));
  }

  @override
  Widget build(BuildContext context) {
    return SafeArea(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(28, 22, 12, 8),
            child: Row(
              children: [
                const Text('书架', style: TextStyle(fontSize: 26)),
                const Spacer(),
                Text('${_items.length}', style: const TextStyle(color: InkColors.mute)),
                IconButton(
                  onPressed: () => Navigator.of(context).push(MaterialPageRoute(builder: (_) => const StatsPage())),
                  icon: const Icon(Icons.bar_chart, color: InkColors.dim, size: 18),
                  tooltip: '阅读统计',
                ),
                IconButton(
                  onPressed: _checking ? null : () => _check(),
                  icon: const Icon(Icons.system_update_alt, color: InkColors.dim, size: 18),
                  tooltip: '检查更新',
                ),
                IconButton(onPressed: _load, icon: const Icon(Icons.refresh, color: InkColors.dim, size: 18)),
              ],
            ),
          ),
          if (_tags.isNotEmpty || _shelves.isNotEmpty)
            Padding(
              padding: const EdgeInsets.fromLTRB(20, 0, 20, 8),
              child: Wrap(
                spacing: 4,
                children: [
                  _chip('全部', _tag.isEmpty && _shelf.isEmpty, () => setState(() {
                    _tag = '';
                    _shelf = '';
                    _load();
                  })),
                  for (final shelf in _shelves)
                    _chip(shelf.name, _shelf == shelf.name, () => setState(() {
                      _shelf = _shelf == shelf.name ? '' : shelf.name;
                      _load();
                    })),
                  for (final tag in _tags)
                    _chip(tag.tag, _tag == tag.tag, () => setState(() {
                      _tag = _tag == tag.tag ? '' : tag.tag;
                      _load();
                    })),
                ],
              ),
            ),
          const Divider(height: 1, color: InkColors.line),
          Expanded(child: _body()),
        ],
      ),
    );
  }

  Widget _chip(String label, bool on, VoidCallback tap) {
    return TextButton(
      onPressed: tap,
      child: Text(label, style: TextStyle(color: on ? InkColors.cinnabar : InkColors.dim)),
    );
  }

  Widget _body() {
    if (_loading) return const Center(child: ProgressRule());
    if (_error != null && _items.isEmpty) return QuietMessage(title: '书架没有打开', detail: _error);
    if (_items.isEmpty) {
      return const QuietMessage(title: '这里还是空的', detail: '下载完成后，漫画会留在这台设备上。标签和自建书架可以筛选。');
    }
    final bytes = _items.fold<int>(0, (sum, comic) => sum + comic.fileSize);
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(28, 10, 28, 0),
          child: Align(
            alignment: Alignment.centerLeft,
            child: Text('占用 ${formatBytes(bytes)}', style: const TextStyle(color: InkColors.mute, fontSize: 12)),
          ),
        ),
        Expanded(
          child: GridView.builder(
            padding: const EdgeInsets.all(22),
            gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(
              maxCrossAxisExtent: 190,
              mainAxisExtent: 310,
              crossAxisSpacing: 18,
              mainAxisSpacing: 20,
            ),
            itemCount: _items.length,
            itemBuilder: (context, index) {
              final comic = _items[index];
              return Stack(
                children: [
                  ComicTile(
                    summary: Summary(id: comic.id, title: comic.title, author: comic.author),
                    coverPath: comic.coverPath,
                    onTap: () => _open(comic),
                  ),
                  if (comic.status != 'complete')
                    const Positioned(left: 6, top: 6, child: TagChip('未完成')),
                  if (comic.localTags.isNotEmpty)
                    Positioned(left: 6, bottom: 46, child: TagChip(comic.localTags.first)),
                  Positioned(
                    right: 0,
                    top: 0,
                    child: PopupMenuButton<String>(
                      icon: const Icon(Icons.more_horiz, size: 16, color: InkColors.mute),
                      color: InkColors.raised,
                      onSelected: (value) {
                        switch (value) {
                          case 'update':
                            _check(ids: [comic.id]);
                          case 'tags':
                            _editTags(comic);
                          case 'shelf':
                            _assignShelf(comic);
                          case 'delete':
                            _delete(comic);
                        }
                      },
                      itemBuilder: (context) => const [
                        PopupMenuItem(value: 'update', child: Text('检查更新')),
                        PopupMenuItem(value: 'tags', child: Text('标签')),
                        PopupMenuItem(value: 'shelf', child: Text('放到书架')),
                        PopupMenuItem(value: 'delete', child: Text('删除')),
                      ],
                    ),
                  ),
                ],
              );
            },
          ),
        ),
      ],
    );
  }
}
