import { Component, input, output } from '@angular/core';

@Component({
  selector: 'app-error-state',
  standalone: true,
  templateUrl: './error-state.html',
  styleUrl: './error-state.css',
})
export class ErrorState {
  readonly title = input<string>('Something went wrong');

  readonly message = input.required<string>();

  readonly requestId = input<string | null>(null);

  readonly retry = output<void>();
}