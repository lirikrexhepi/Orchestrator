import { forwardRef, type InputHTMLAttributes, type TextareaHTMLAttributes } from 'react'

export type FieldVariant = 'plain' | 'soft'

export interface TextFieldProps extends InputHTMLAttributes<HTMLInputElement> {
  variant?: FieldVariant
}

export const TextField = forwardRef<HTMLInputElement, TextFieldProps>(function TextField({ variant = 'soft', className = '', ...rest }, ref) {
  return <input ref={ref} data-variant={variant} className={`k-field ${className}`} {...rest} />
})

export interface TextAreaProps extends TextareaHTMLAttributes<HTMLTextAreaElement> {
  variant?: FieldVariant
}

export const TextArea = forwardRef<HTMLTextAreaElement, TextAreaProps>(function TextArea({ variant = 'soft', className = '', ...rest }, ref) {
  return <textarea ref={ref} data-variant={variant} className={`k-field ${className}`} {...rest} />
})
