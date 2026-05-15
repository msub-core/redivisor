import { zodResolver } from '@hookform/resolvers/zod';
import {
  type FieldValues,
  type Resolver,
  useForm,
  type UseFormProps,
  type UseFormReturn,
} from 'react-hook-form';
import type { z, ZodType } from 'zod';

// useZodForm wires a zod schema into react-hook-form's useForm with
// onTouched validation so errors appear after the user blurs a field
// rather than on every keystroke from the start.
//
// The third generic on useForm/UseFormReturn (TTransformedValues)
// defaults to TFieldValues but TypeScript can't infer it through a
// generic wrapper without the explicit pass-through, so we pin it to
// the input type — schemas in this project don't transform shapes.
export function useZodForm<TSchema extends ZodType<FieldValues, FieldValues>>(
  schema: TSchema,
  options?: Omit<UseFormProps<z.output<TSchema>>, 'resolver'>,
): UseFormReturn<z.output<TSchema>, unknown, z.output<TSchema>> {
  type Values = z.output<TSchema>;
  return useForm<Values, unknown, Values>({
    // zodResolver types its transformed type as z.output<TSchema>; our
    // schemas don't change shape so z.input and z.output match at
    // runtime, but TypeScript can't prove that. Cast to align the
    // resolver with the UseFormReturn signature consumers expect.
    resolver: zodResolver(schema) as Resolver<Values, unknown, Values>,
    mode: 'onTouched',
    ...options,
  });
}
