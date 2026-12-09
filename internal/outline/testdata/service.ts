import { Foo } from "./foo";

/** User service. */
@Injectable()
export class UserService extends Base<User> implements OnInit {
  private cache = new Map<string, User>();

  constructor(private readonly http: HttpClient) {
    super();
  }

  async load(id: string): Promise<User | undefined> {
    if (!id) {
      return undefined;
    }
    const tpl = `{${id}}`;
    return this.cache.get(id) ?? ({ id } as User);
  }

  get size(): number {
    return this.cache.size;
  }

  static create(): UserService {
    return new UserService(null as any);
  }
}

export interface Options<T = string> {
  name: T;
  run(): void;
}

export type Handler = (e: Event) => void;

export enum Color { Red, Green }

export function parse<T>(
  input: string,
  opts: Options<T>,
): T[] {
  const re = /\{(\w+)\}/g; // braces in regex
  return [];
}

export const double = async (n: number): Promise<number> => {
  return n * 2;
};

const helper = (a: number) => a + 1;

export default function main() {}
