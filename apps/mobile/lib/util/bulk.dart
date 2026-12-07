import '../api/models.dart';
import 'format.dart' as fmt;

/// Helpers for the dashboard's multi-select "Označi kao plaćeno" mode —
/// mirrors the bulk selection logic in `apps/server/assets/js/app.js`.

/// Whether a receipt can be picked in selection mode. Paid receipts (by the
/// user or the provider) have nothing left to mark.
bool isSelectable(Receipt r) => !fmt.isPaid(r);

/// Selected receipts that are still in [visible] and unpaid, so the action only
/// touches what the user currently sees.
List<Receipt> selectedReceipts(List<Receipt> visible, Set<String> selected) => [
  for (final r in visible)
    if (isSelectable(r) && selected.contains(r.url)) r,
];

/// Formatted total of [items] when they share one currency; `''` otherwise
/// (summing mixed currencies would be meaningless) or when nothing has an
/// amount.
String selectedTotal(List<Receipt> items) {
  if (items.isEmpty) return '';
  final currencies = {
    for (final r in items) r.currency.isEmpty ? 'RSD' : r.currency,
  };
  if (currencies.length != 1) return '';
  final sum = items.fold<double>(0, (acc, r) => acc + r.amount);
  return sum > 0 ? fmt.formatMoney(sum, currencies.first) : '';
}

/// Marks every receipt in [items] as paid via [markPaid], in parallel, and
/// returns the ones whose request failed so the caller can keep them selected.
Future<List<Receipt>> markAllPaid(
  List<Receipt> items,
  Future<void> Function(Receipt r) markPaid,
) async {
  final results = await Future.wait(
    items.map((r) async {
      try {
        await markPaid(r);
        return true;
      } catch (_) {
        return false;
      }
    }),
  );
  return [
    for (var i = 0; i < items.length; i++)
      if (!results[i]) items[i],
  ];
}
