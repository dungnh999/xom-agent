import { Slot } from '@radix-ui/react-slot';
import { cva } from 'class-variance-authority';
import type { ComponentProps } from 'react';
import { cn } from '../../lib/utils';

const buttonVariants = cva('', {
  variants: {
    variant: {
      default: 'btn',
      primary: 'btn primary',
      icon: 'iconbtn shrink-0',
    },
  },
  defaultVariants: { variant: 'default' },
});

type ButtonProps = ComponentProps<'button'> & {
  asChild?: boolean;
  variant?: 'default' | 'primary' | 'icon';
};

export function Button({ asChild, className, variant, type = 'button', ...props }: ButtonProps) {
  const Component = asChild ? Slot : 'button';
  return (
    <Component
      data-slot="button"
      className={cn(buttonVariants({ variant }), className)}
      {...(asChild ? {} : { type })}
      {...props}
    />
  );
}
