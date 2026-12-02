#import <UIKit/UIKit.h>

@interface Records : UIViewController
@property(nonatomic, strong) UITextField *field;
@property(nonatomic, strong) UILabel *result;
@property(nonatomic, strong) UILabel *count;
@property(nonatomic) NSInteger saves;
@end
@implementation Records
- (void)viewDidLoad {
    [super viewDidLoad];
    self.view.backgroundColor = UIColor.systemBackgroundColor;
    self.field = [UITextField new];
    self.field.placeholder = @"Record";
    self.field.accessibilityIdentifier = @"recordField";
    self.field.accessibilityLabel = @"Record";
    self.field.borderStyle = UITextBorderStyleRoundedRect;
    self.field.autocorrectionType = UITextAutocorrectionTypeNo;
    UIButton *save = [UIButton buttonWithType:UIButtonTypeSystem];
    [save setTitle:@"Save" forState:UIControlStateNormal];
    save.accessibilityIdentifier = @"saveButton";
    [save addTarget:self action:@selector(save:) forControlEvents:UIControlEventTouchUpInside];
    self.result = [UILabel new]; self.result.text = @"Ready";
    self.count = [UILabel new]; self.count.text = @"Saves: 0";
    UIStackView *form = [[UIStackView alloc] initWithArrangedSubviews:@[self.field, save, self.result, self.count]];
    form.axis = UILayoutConstraintAxisVertical; form.spacing = 12;
    form.translatesAutoresizingMaskIntoConstraints = NO;
    [self.view addSubview:form];
    UILayoutGuide *safe = self.view.safeAreaLayoutGuide;
    [NSLayoutConstraint activateConstraints:@[
        [form.leadingAnchor constraintEqualToAnchor:safe.leadingAnchor constant:20],
        [form.trailingAnchor constraintEqualToAnchor:safe.trailingAnchor constant:-20],
        [form.topAnchor constraintEqualToAnchor:safe.topAnchor constant:20]
    ]];
}
- (void)save:(id)sender {
    [self.field resignFirstResponder];
    self.result.text = [@"Saved: " stringByAppendingString:self.field.text ?: @""];
    self.count.text = [NSString stringWithFormat:@"Saves: %ld", (long)++self.saves];
}
@end

@interface Scene : UIResponder <UIWindowSceneDelegate>
@property(nonatomic, strong) UIWindow *window;
@end
@implementation Scene
- (void)scene:(UIScene *)scene willConnectToSession:(UISceneSession *)session options:(UISceneConnectionOptions *)options {
    self.window = [[UIWindow alloc] initWithWindowScene:(UIWindowScene *)scene];
    self.window.rootViewController = [Records new];
    [self.window makeKeyAndVisible];
}
@end

@interface App : UIResponder <UIApplicationDelegate>
@end
@implementation App
- (UISceneConfiguration *)application:(UIApplication *)application configurationForConnectingSceneSession:(UISceneSession *)session options:(UISceneConnectionOptions *)options {
    UISceneConfiguration *config = [[UISceneConfiguration alloc] initWithName:@"Records" sessionRole:session.role];
    config.delegateClass = Scene.class;
    return config;
}
@end
int main(int argc, char **argv) {
    @autoreleasepool { return UIApplicationMain(argc, argv, nil, NSStringFromClass(App.class)); }
}
