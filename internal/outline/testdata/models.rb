# frozen_string_literal: true

module Billing
  # An invoice.
  class Invoice < Base
    TAX = 0.2

    def initialize(total)
      @total = total
    end

    def total_with_tax
      @total * (1 + TAX)
    end

    def self.build(attrs = {})
      new(attrs[:total])
    end

    def paid? = @paid

    def open?; !@paid; end

    private

    def secret
      items.each do |i|
        puts i
      end
      if @total > 0
        :ok
      end
    end
  end

  module Helpers
    def fmt(n)
      format("%.2f", n)
    end
  end
end
