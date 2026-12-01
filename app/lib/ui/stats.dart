import 'package:flutter/material.dart';

import '../engine/client.dart';
import '../engine/models.dart';
import '../session.dart';
import '../theme.dart';
import 'widgets.dart';

class StatsPage extends StatefulWidget {
  const StatsPage({super.key});

  @override
  State<StatsPage> createState() => _StatsPageState();
}

class _StatsPageState extends State<StatsPage> {
  ReadingStats? _stats;
  String? _error;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _load());
  }

  Future<void> _load() async {
    try {
      final stats = await SessionScope.of(context).api.readingStats();
      if (!mounted) return;
      setState(() {
        _stats = stats;
        _error = null;
      });
    } on EngineException catch (err) {
      if (!mounted) return;
      setState(() => _error = err.message);
    }
  }

  @override
  Widget build(BuildContext context) {
    final stats = _stats;
    return Scaffold(
      appBar: AppBar(
        backgroundColor: InkColors.bg,
        foregroundColor: InkColors.paper,
        elevation: 0,
        title: const Text('阅读统计', style: TextStyle(fontSize: 18)),
      ),
      body: stats == null
          ? Center(child: _error == null ? const ProgressRule() : Text(_error!, style: const TextStyle(color: InkColors.cinnabar)))
          : ListView(
              padding: const EdgeInsets.fromLTRB(28, 28, 28, 48),
              children: [
                const Text('这些数字只在这台设备上，按翻过的页和打开阅读的时间估算。', style: TextStyle(color: InkColors.mute, height: 1.4)),
                const SizedBox(height: 22),
                _row('读完', '${stats.finished} 本'),
                _row('翻过', '${stats.pagesRead} 页'),
                _row('打开过', '${stats.opened} 本'),
                _row('阅读时间', readingDuration(stats.seconds)),
                const SizedBox(height: 28),
                SectionLabel('近 ${stats.windowDays} 天'),
                const SizedBox(height: 12),
                _row('翻过', '${stats.windowPages} 页'),
                _row('阅读时间', readingDuration(stats.windowSeconds)),
                _row('读完', '${stats.windowFinished} 本'),
              ],
            ),
    );
  }

  Widget _row(String label, String value) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 8),
      child: Row(
        children: [
          Text(label, style: const TextStyle(color: InkColors.mute)),
          const Spacer(),
          Text(value, style: const TextStyle(fontSize: 18)),
        ],
      ),
    );
  }
}
