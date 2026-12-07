
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ErrorState } from './error-state';

describe('ErrorState', () => {
  let fixture: ComponentFixture<ErrorState>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [ErrorState],
    }).compileComponents();

    fixture = TestBed.createComponent(ErrorState);

    fixture.componentRef.setInput('message', 'Unable to load events.');
    fixture.componentRef.setInput('title', 'Connection failed');
    fixture.componentRef.setInput('requestId', 'request-123');

    fixture.detectChanges();
  });

  it('should create', () => {
    expect(fixture.componentInstance).toBeTruthy();
  });

  it('should display the supplied error information', () => {
    const element: HTMLElement = fixture.nativeElement;

    expect(element.textContent).toContain('Connection failed');
    expect(element.textContent).toContain('Unable to load events.');
    expect(element.textContent).toContain('request-123');
  });

  it('should emit retry when the retry button is clicked', () => {
    let retryEmitted = false;

    fixture.componentInstance.retry.subscribe(() => {
      retryEmitted = true;
    });

    const button: HTMLButtonElement =
      fixture.nativeElement.querySelector('button');

    button.click();

    expect(retryEmitted).toBe(true);
  });
});
