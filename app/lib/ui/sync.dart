import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';

import '../engine/client.dart';
import '../engine/models.dart';
import '../session.dart';
import '../theme.dart';

class SyncPage extends StatefulWidget {
  const SyncPage({super.key});

  @override
  State<SyncPage> createState() => _SyncPageState();
}

class _SyncPageState extends State<SyncPage> {
  final _host = TextEditingController();
  final _port = TextEditingController();
  final _code = TextEditingController();
  SyncOffer _offer = const SyncOffer();
  SyncPull _pull = const SyncPull();
  String? _note;
  Timer? _timer;

  @override
  void dispose() {
    _timer?.cancel();
    _host.dispose();
    _port.dispose();
    _code.dispose();
    super.dispose();
  }

  Future<void> _send() async {
    try {
      final offer = await SessionScope.of(context).api.startSync();
      if (!mounted) return;
      setState(() {
        _offer = offer;
        _note = null;
      });
    } on EngineException catch (err) {
      setState(() => _note = err.message);
    }
  }

  Future<void> _stop() async {
    try {
      await SessionScope.of(context).api.stopSync();
      if (!mounted) return;
      setState(() => _offer = const SyncOffer());
    } on EngineException catch (err) {
      setState(() => _note = err.message);
    }
  }

  Future<void> _receive() async {
    final pasted = parseSyncPayload(_host.text);
    final host = pasted?.hosts.isNotEmpty == true ? pasted!.hosts.first : _host.text.trim();
    final port = pasted != null && pasted.port > 0 ? pasted.port : int.tryParse(_port.text.trim()) ?? 0;
    final code = pasted != null && pasted.code.isNotEmpty ? pasted.code : _code.text.trim();
    try {
      final pull = await SessionScope.of(context).api.startPull(host: host, port: port, code: code);
      if (!mounted) return;
      setState(() {
        _pull = pull;
        _note = null;
      });
      _timer?.cancel();
      _timer = Timer.periodic(const Duration(seconds: 1), (_) => _refreshPull());
    } on EngineException catch (err) {
      setState(() => _note = err.message);
    }
  }

  Future<void> _refreshPull() async {
    try {
      final pull = await SessionScope.of(context).api.pullStatus();
      if (!mounted) return;
      setState(() => _pull = pull);
      if (pull.finished) _timer?.cancel();
    } on EngineException catch (err) {
      if (!mounted) return;
      setState(() => _note = err.message);
      _timer?.cancel();
    }
  }

  @override
  Widget build(BuildContext context) {
    final qr = _offer.qr.isEmpty ? null : base64Decode(_offer.qr);
    return Scaffold(
      appBar: AppBar(
        backgroundColor: InkColors.bg,
        foregroundColor: InkColors.paper,
        elevation: 0,
        title: const Text('局域网同步', style: TextStyle(fontSize: 18)),
      ),
      body: ListView(
        padding: const EdgeInsets.fromLTRB(28, 20, 28, 40),
        children: [
          const Text(
            '只在同一局域网里传书架、进度、标签和阅读记录。需要配对码，十分钟后自动停止。不会发到公网。',
            style: TextStyle(color: InkColors.mute, height: 1.45),
          ),
          const SizedBox(height: 18),
          const Text('发送', style: TextStyle(fontSize: 18)),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            children: [
              TextButton(onPressed: _send, child: const Text('开始发送')),
              TextButton(onPressed: _offer.active ? _stop : null, child: const Text('停止')),
            ],
          ),
          if (_offer.active) ...[
            const SizedBox(height: 8),
            Text(_offer.code, style: const TextStyle(fontSize: 36, letterSpacing: 8)),
            const SizedBox(height: 6),
            Text(
              _offer.hosts.isEmpty ? '没有发现局域网地址。对方如果在这台机器上，可以用 127.0.0.1。' : '地址 ${_offer.hosts.join('，')}  端口 ${_offer.port}',
              style: const TextStyle(color: InkColors.dim, height: 1.4),
            ),
            if (qr != null) ...[
              const SizedBox(height: 12),
              Image.memory(qr, width: 180, height: 180),
            ],
            const SizedBox(height: 8),
            SelectableText(_offer.payload, style: const TextStyle(color: InkColors.mute, fontSize: 12)),
          ],
          const SizedBox(height: 28),
          const Text('接收', style: TextStyle(fontSize: 18)),
          const SizedBox(height: 8),
          TextField(controller: _host, decoration: const InputDecoration(hintText: '对方地址，或粘贴配对内容')),
          const SizedBox(height: 8),
          TextField(controller: _port, decoration: const InputDecoration(hintText: '端口'), keyboardType: TextInputType.number),
          const SizedBox(height: 8),
          TextField(controller: _code, decoration: const InputDecoration(hintText: '6 位配对码'), keyboardType: TextInputType.number),
          Align(
            alignment: Alignment.centerLeft,
            child: TextButton(onPressed: _receive, child: const Text('开始接收')),
          ),
          if (_pull.message.isNotEmpty || _pull.running)
            Text(
              _pull.total > 0 ? '${_pull.message}  ${_pull.done}/${_pull.total}' : _pull.message,
              style: const TextStyle(color: InkColors.brass, height: 1.4),
            ),
          if (_note != null) ...[
            const SizedBox(height: 8),
            Text(_note!, style: const TextStyle(color: InkColors.cinnabar, height: 1.4)),
          ],
        ],
      ),
    );
  }
}
