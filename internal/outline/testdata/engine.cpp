#include <vector>
#include <string>

namespace eng {

struct Fwd;

/** A vector wrapper. */
template <typename T>
class Buffer {
public:
    Buffer() : size_(0) {}
    ~Buffer() {}

    T& at(int i) {
        return data_[i];
    }

    static int count(const std::string& s = "{}") const {
        return s.size();
    }

private:
    std::vector<T> data_;
    int size_;
};

enum class Mode { Fast, Slow };

int Buffer<int>::other(int a) {
    return a;
}

static void helper(int a,
                   int b) {
    if (a) { b++; }
}

int main(int argc, char** argv)
{
    return 0;
}

} // namespace eng
