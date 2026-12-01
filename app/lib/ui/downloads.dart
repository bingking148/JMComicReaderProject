import 'package:flutter/material.dart';

import '../engine/models.dart';
import '../session.dart';
import '../theme.dart';
import 'detail.dart';
import 'widgets.dart';

class DownloadsPage extends StatelessWidget {
  const DownloadsPage({super.key});

  @override
  Widget build(BuildContext context) {
    final session = SessionScope.of(context);
    final jobs = session.jobs;
    return SafeArea(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(28, 22, 12, 12),
            child: Row(
              children: [
                const Text('下载', style: TextStyle(fontSize: 26)),
                const Spacer(),
                TextButton(
                  onPressed: jobs.isEmpty
                      ? null
                      : () async {
                          await session.api.pauseAll();
                          await session.refreshJobs();
                        },
                  child: const Text('全部暂停'),
                ),
                TextButton(
                  onPressed: jobs.isEmpty
                      ? null
                      : () async {
                          await session.api.resumeAll();
                          await session.refreshJobs();
                        },
                  child: const Text('全部继续'),
                ),
              ],
            ),
          ),
          const Divider(height: 1, color: InkColors.line),
          Expanded(
            child: jobs.isEmpty
                ? const QuietMessage(title: '没有下载任务', detail: '从详情页开始下载，或在搜索结果里多选后加入队列。进度和未完成的页会留下来，可以继续。')
                : ListView.separated(
                    padding: const EdgeInsets.symmetric(vertical: 8),
                    itemCount: jobs.length,
                    separatorBuilder: (_, _) => const Divider(height: 1, color: InkColors.line),
                    itemBuilder: (context, index) => _JobRow(
                      job: jobs[index],
                      onUp: index == 0
                          ? null
                          : () => _move(context, jobs, index, index - 1),
                      onDown: index == jobs.length - 1
                          ? null
                          : () => _move(context, jobs, index, index + 1),
                    ),
                  ),
          ),
        ],
      ),
    );
  }
}

Future<void> _move(BuildContext context, List<Job> jobs, int from, int to) async {
  final ids = jobs.map((job) => job.albumId).toList();
  final id = ids.removeAt(from);
  ids.insert(to, id);
  final session = SessionScope.of(context);
  await session.api.reorder(ids);
  await session.refreshJobs();
}

class _JobRow extends StatelessWidget {
  const _JobRow({required this.job, this.onUp, this.onDown});
  final Job job;
  final VoidCallback? onUp;
  final VoidCallback? onDown;

  @override
  Widget build(BuildContext context) {
    final session = SessionScope.of(context);
    return InkWell(
      onTap: () => Navigator.of(context).push(MaterialPageRoute(builder: (_) => DetailPage(id: job.albumId))),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(28, 16, 20, 16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(child: Text(job.title, maxLines: 1, overflow: TextOverflow.ellipsis)),
                Text(_status(job.status), style: const TextStyle(color: InkColors.mute, fontSize: 12)),
              ],
            ),
            const SizedBox(height: 8),
            ProgressRule(value: job.track),
            const SizedBox(height: 8),
            Row(
              children: [
                Expanded(
                  child: Text(
                    job.total > 0 ? '${job.done}/${job.total}  ${job.message}' : job.message,
                    style: const TextStyle(color: InkColors.dim, fontSize: 12),
                  ),
                ),
                if (onUp != null) IconButton(onPressed: onUp, icon: const Icon(Icons.arrow_upward, size: 16, color: InkColors.mute)),
                if (onDown != null) IconButton(onPressed: onDown, icon: const Icon(Icons.arrow_downward, size: 16, color: InkColors.mute)),
                if (job.active)
                  TextButton(
                    onPressed: () async {
                      await session.api.pause(job.albumId);
                      await session.refreshJobs();
                    },
                    child: const Text('暂停'),
                  )
                else if (job.status != 'complete')
                  TextButton(
                    onPressed: () async {
                      await session.api.resume(job.albumId);
                      await session.refreshJobs();
                    },
                    child: const Text('继续'),
                  ),
                if (job.status != 'complete')
                  TextButton(
                    onPressed: () async {
                      final confirmed = await showDialog<bool>(
                        context: context,
                        builder: (context) => AlertDialog(
                          title: const Text('取消下载'),
                          content: const Text('已下载的页面会删除。之后再继续会重新下载。'),
                          actions: [
                            TextButton(onPressed: () => Navigator.pop(context, false), child: const Text('留下')),
                            TextButton(onPressed: () => Navigator.pop(context, true), child: const Text('取消并删除')),
                          ],
                        ),
                      );
                      if (confirmed != true) return;
                      await session.api.cancel(job.albumId);
                      await session.refreshJobs();
                    },
                    child: const Text('取消'),
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  String _status(String status) {
    switch (status) {
      case 'running':
        return '下载中';
      case 'queued':
        return '排队';
      case 'held':
        return '等待 Wi-Fi';
      case 'paused':
        return '已暂停';
      case 'complete':
        return '完成';
      case 'error':
        return '有失败页';
      case 'canceled':
        return '已取消';
      default:
        return status;
    }
  }
}
