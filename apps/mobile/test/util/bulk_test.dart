import 'package:flutter_test/flutter_test.dart';
import 'package:preuzmi_mobile/api/models.dart';
import 'package:preuzmi_mobile/util/bulk.dart';
import 'package:preuzmi_mobile/util/format.dart' show formatMoney;

import '../support/fixtures.dart';

void main() {
  group('isSelectable', () {
    test('is true only for unpaid receipts', () {
      expect(isSelectable(buildReceipt()), isTrue);
      expect(isSelectable(buildReceipt(paid: true)), isFalse);
      expect(isSelectable(buildReceipt(status: 'plaćeno')), isFalse);
    });
  });

  group('selectedReceipts', () {
    test('keeps only selected, visible, unpaid receipts in view order', () {
      final a = buildReceipt(url: 'a');
      final b = buildReceipt(url: 'b', paid: true);
      final c = buildReceipt(url: 'c');
      final d = buildReceipt(url: 'd');

      final got = selectedReceipts([a, b, c, d], {'c', 'a', 'b', 'hidden'});

      expect(got.map((r) => r.url), ['a', 'c']);
    });
  });

  group('selectedTotal', () {
    test('is empty for no receipts', () {
      expect(selectedTotal(const []), '');
    });

    test('sums amounts when all share one currency', () {
      final items = [
        buildReceipt(amount: 1000),
        buildReceipt(amount: 234, currency: ''),
      ];

      expect(selectedTotal(items), formatMoney(1234, 'RSD'));
    });

    test('is empty for mixed currencies', () {
      final items = [
        buildReceipt(amount: 1000),
        buildReceipt(amount: 10, currency: 'EUR'),
      ];

      expect(selectedTotal(items), '');
    });

    test('is empty when nothing has an amount', () {
      expect(selectedTotal([buildReceipt(), buildReceipt()]), '');
    });
  });

  group('markAllPaid', () {
    test(
      'calls markPaid for every receipt and returns none on success',
      () async {
        final items = [buildReceipt(url: 'a'), buildReceipt(url: 'b')];
        final called = <String>[];

        final failed = await markAllPaid(items, (r) async => called.add(r.url));

        expect(called, unorderedEquals(['a', 'b']));
        expect(failed, isEmpty);
      },
    );

    test('returns the receipts whose request failed', () async {
      final items = [
        buildReceipt(url: 'a'),
        buildReceipt(url: 'b'),
        buildReceipt(url: 'c'),
      ];

      final failed = await markAllPaid(items, (Receipt r) async {
        if (r.url == 'b') throw Exception('boom');
      });

      expect(failed.map((r) => r.url), ['b']);
    });
  });
}
