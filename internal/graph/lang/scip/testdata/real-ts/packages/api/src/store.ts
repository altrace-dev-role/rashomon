/** A place rows go. SECRETWORD */
export interface Sink {
  write(row: string): void;
}

/** Keeps the rows it is given. SECRETWORD */
export class Store implements Sink {
  private rows: string[] = [];

  write(row: string): void {
    this.rows.push(row);
  }

  size(): number {
    return this.rows.length;
  }
}

/** Makes an empty store. SECRETWORD */
export function open(): Store {
  return new Store();
}
