#import <Foundation/Foundation.h>

@interface Cache : NSObject
- (void)put:(NSString *)k;
+ (instancetype)shared;
@end

@implementation Cache

+ (instancetype)shared {
    static Cache *c;
    return c;
}

- (void)put:(NSString *)k {
    NSLog(@"{%@}", k);
}

@end

int helper(int a) {
    return a;
}
