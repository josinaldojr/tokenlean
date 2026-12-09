using System;

namespace Shop.Core
{
    /// <summary>A cart.</summary>
    [Serializable]
    public sealed class Cart : IDisposable
    {
        private readonly string _id = "{x}";

        public string Name { get; set; }

        public int Count => items.Count;

        public Cart(string name)
        {
            Name = name;
        }

        [Obsolete]
        public async Task<decimal> TotalAsync(
            int taxPercent,
            bool includeShipping)
        {
            await Task.Delay(1);
            if (includeShipping)
            {
                return 1m;
            }
            return 0m;
        }

        public void Dispose() { }

        public interface IPricer
        {
            decimal Price(string sku);
        }

        public enum Kind { A, B }
    }

    public record Money(decimal Amount, string Currency);
}
