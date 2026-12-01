import 'package:flutter/material.dart';

import '../engine/client.dart';
import '../engine/models.dart';
import '../reader/reader_screen.dart';
import '../session.dart';
import '../theme.dart';
import 'widgets.dart';

class HistoryPage extends StatefulWidget {
  const HistoryPage({super.key});

  @override
  State<HistoryPage> createState() => _HistoryPageState();
}

class _HistoryPageState extends State<HistoryPage> {
  List<HistoryEntry> _items = const [];
  bool _loading = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _load());
  }

  Future<void> _load() async {
    try {
      final items = await SessionScope.of(context).api.readingHistory();
      if (!mounted) return;
      setState(() {
        _items = items;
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

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        backgroundColor: InkColors.bg,
        foregroundColor: InkColors.paper,
        elevation: 0,
        title: const Text('阅读记录', style: TextStyle(fontSize: 18)),
      ),
      body: _loading
          ? const Center(child: ProgressRule())
          : _error != null
              ? QuietMessage(title: '记录没有打开', detail: _error)
              : _items.isEmpty
                  ? const QuietMessage(title: '还没有读过', detail: '打开一本已下载的漫画后，进度会留在这里。')
                  : ListView.separated(
                      itemCount: _items.length,
                      separatorBuilder: (_, _) => const Divider(height: 1, color: InkColors.line),
                      itemBuilder: (context, index) {
                        final item = _items[index];
                        return ListTile(
                          title: Text(item.title, maxLines: 1, overflow: TextOverflow.ellipsis),
                          subtitle: Text(
                            '${readingPlace(item.page)}${item.finished ? ' · 已读完' : ''}',
                            style: const TextStyle(color: InkColors.mute),
                          ),
                          onTap: () => Navigator.of(context).push(MaterialPageRoute(
                            builder: (_) => ReaderScreen(albumId: item.albumId, initialChapterId: item.chapterId),
                          )),
                        );
                      },
                    ),
    );
  }
}
