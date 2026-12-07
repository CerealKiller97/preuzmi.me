import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:preuzmi_mobile/api/models.dart';
import 'package:preuzmi_mobile/theme/app_theme.dart';
import 'package:preuzmi_mobile/widgets/receipt_card.dart';

import '../support/fixtures.dart';

Widget _wrap(Widget child) => MaterialApp(
  theme: AppTheme.light(),
  home: Scaffold(body: SingleChildScrollView(child: child)),
);

Widget _card(
  Receipt r, {
  bool selectionMode = false,
  bool selected = false,
  VoidCallback? onToggle,
}) => ReceiptCard(
  receipt: r,
  onOpenQr: () {},
  onOpenPdf: () {},
  selectionMode: selectionMode,
  selected: selected,
  onToggleSelected: onToggle,
);

void main() {
  testWidgets('shows no checkbox outside selection mode', (tester) async {
    await tester.pumpWidget(_wrap(_card(buildReceipt())));

    expect(find.byType(Checkbox), findsNothing);
  });

  testWidgets('unpaid card in selection mode toggles via checkbox and tap', (
    tester,
  ) async {
    var toggles = 0;
    await tester.pumpWidget(
      _wrap(
        _card(buildReceipt(), selectionMode: true, onToggle: () => toggles++),
      ),
    );

    expect(find.byType(Checkbox), findsOneWidget);

    await tester.tap(find.byType(Checkbox));
    await tester.tap(find.text('06-2026'));

    expect(toggles, 2);
  });

  testWidgets('paid card in selection mode is dimmed and not selectable', (
    tester,
  ) async {
    var toggles = 0;
    await tester.pumpWidget(
      _wrap(
        _card(
          buildReceipt(paid: true),
          selectionMode: true,
          onToggle: () => toggles++,
        ),
      ),
    );

    expect(find.byType(Checkbox), findsNothing);
    expect(
      find.byWidgetPredicate((w) => w is Opacity && w.opacity == 0.5),
      findsOneWidget,
    );

    await tester.tap(find.text('06-2026'));

    expect(toggles, 0);
  });

  testWidgets('overdue card header stays on one line on a narrow card', (
    tester,
  ) async {
    // Test text is Ahem (square glyphs, wider than real fonts), so 420 here is
    // about as tight as a narrow phone; the long label must still ellipsize.
    tester.view.physicalSize = const Size(420, 900);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);

    await tester.pumpWidget(
      _wrap(
        _card(
          buildReceipt(
            provider: 'eupravnik',
            label: 'Stan na Novom Beogradu',
            dueAt: dueInDays(-5),
          ),
          selectionMode: true,
          onToggle: () {},
        ),
      ),
    );

    // No RenderFlex overflow, and the due badge is icon-only.
    expect(tester.takeException(), isNull);
    expect(find.byIcon(Icons.error_outline_rounded), findsOneWidget);
    expect(find.text('Dospeo'), findsNothing);
    final label = tester.widget<Text>(
      find.textContaining('Stan na Novom Beogradu'),
    );
    expect(label.overflow, TextOverflow.ellipsis);
  });
}
