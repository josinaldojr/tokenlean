import 'dart:async';

/// A shopping cart.
abstract class Cart<T extends Item> {
  final List<T> items = [];

  Cart();

  Future<void> add(T item) async {
    items.add(item);
  }

  int get count => items.length;

  static String label(String s) {
    return '{$s}';
  }

  double total(
    double tax,
    bool shipping,
  ) {
    return 0;
  }
}

mixin Logger {
  void log(String m) => print(m);
}

enum Kind { a, b }

extension Names on List<String> {
  String joined() => join(',');
}

Future<int> compute(int x) async {
  if (x > 0) {
    return x;
  }
  return 0;
}

void main() {
  runApp();
}
