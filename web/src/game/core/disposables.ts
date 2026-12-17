/** What a thing built piece by piece must let go of, in the reverse of the order it took them: the last made goes first. */
export class Disposables {
  private fns: (() => void)[] = [];

  /** Takes a disposal; returns its subject, so a build reads `const x = bag.own(new X(), (x) => x.dispose())`. */
  own<T>(subject: T, dispose: (subject: T) => void): T {
    this.fns.push(() => {
      dispose(subject);
    });
    return subject;
  }

  add(dispose: () => void): void {
    this.fns.push(dispose);
  }

  /** Lets go of everything taken, last first; one that throws doesn't keep the rest held, the first error is thrown once all ran and each later one is logged. The bag is empty and usable again. */
  dispose(): void {
    const fns = this.fns.reverse();
    this.fns = [];
    const errors: unknown[] = [];
    for (const fn of fns) {
      try {
        fn();
      } catch (err) {
        errors.push(err);
      }
    }
    for (const later of errors.slice(1)) {
      console.error('finga: a disposal failed after another', later);
    }
    if (errors.length > 0) {
      throw errors[0];
    }
  }
}
