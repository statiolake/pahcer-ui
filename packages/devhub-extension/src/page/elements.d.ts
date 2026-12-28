import type { DetailedHTMLProps, HTMLAttributes } from 'react';

type Element<Extra> = DetailedHTMLProps<HTMLAttributes<HTMLElement>, HTMLElement> & Extra;

declare module 'react' {
  namespace JSX {
    /** DevHub が描く要素。 */
    interface IntrinsicElements {
      'dh-wait': Element<{ label: string; line?: boolean }>;
      'dh-empty': Element<{ heading: string; message: string }>;
      'dh-failure': Element<{ heading: string; message: string }>;
      'dh-splitter': Element<{ for: string; min: string; max: string }>;
    }
  }
}
