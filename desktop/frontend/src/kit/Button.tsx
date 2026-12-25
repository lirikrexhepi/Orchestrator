import { forwardRef, type ButtonHTMLAttributes } from 'react'

export type ButtonVariant = 'plain' | 'ghost' | 'soft' | 'solid' | 'accent' | 'danger' | 'float'
export type ButtonTone = 'inherit' | 'faint' | 'muted' | 'normal' | 'strong'

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant
  tone?: ButtonTone
  selected?: boolean
}

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(function Button(
  { variant = 'plain', tone = 'inherit', selected, type = 'button', className, ...rest },
  ref,
) {
  return (
    <button
      ref={ref}
      type={type}
      data-gel={variant === 'plain' ? 'dim' : ''}
      data-variant={variant}
      data-tone={tone}
      data-selected={selected ? '' : undefined}
      className={className ? `k-btn ${className}` : 'k-btn'}
      {...rest}
    />
  )
})

export interface IconButtonProps extends ButtonProps {
  size: number
  radius?: number
}

export const IconButton = forwardRef<HTMLButtonElement, IconButtonProps>(function IconButton(
  { size, radius, variant = 'ghost', tone = 'muted', className, style, ...rest },
  ref,
) {
  return (
    <Button
      ref={ref}
      variant={variant}
      tone={tone}
      className={`flex items-center justify-center ${className ?? ''}`}
      style={{ width: size, height: size, borderRadius: radius ?? size / 2, ...style }}
      {...rest}
    />
  )
})
