package com.acme.orders;

import java.util.List;

/**
 * An order.
 */
@Entity
@Table(name = "orders")
public class Order<T extends Item> implements Comparable<Order<T>> {
    private static final String KEY = "{not a block}";
    private final List<T> items;

    public Order(List<T> items) {
        this.items = items;
    }

    @Override
    public int compareTo(Order<T> other) {
        return Integer.compare(items.size(), other.items.size());
    }

    public <R> R fold(
            R init,
            java.util.function.BiFunction<R, T, R> f) throws Exception {
        R acc = init;
        for (T t : items) {
            acc = f.apply(acc, t);
        }
        return acc;
    }

    static class Builder {
        private int n;

        Builder with(int n) {
            this.n = n;
            return this;
        }
    }

    interface Visitor {
        void visit(Order<?> o);
    }

    enum Status { NEW, DONE }

    abstract void run();
}
