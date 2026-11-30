function Resolver(): ClassDecorator {
  return () => undefined;
}

// The framework finds the class by its decorator and calls its public methods.
@Resolver()
export class FeedResolver {
  feed(): string[] {
    return [];
  }
}
