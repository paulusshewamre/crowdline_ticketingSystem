
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { EmptyState } from './empty-state';

describe('EmptyState', () => {
  let fixture: ComponentFixture<EmptyState>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [EmptyState],
    }).compileComponents();

    fixture = TestBed.createComponent(EmptyState);

    fixture.componentRef.setInput('title', 'No events found');
    fixture.componentRef.setInput(
      'description',
      'There are currently no events available.',
    );

    fixture.detectChanges();
  });

  it('should create', () => {
    expect(fixture.componentInstance).toBeTruthy();
  });

  it('should display the supplied title and description', () => {
    const element: HTMLElement = fixture.nativeElement;

    expect(element.textContent).toContain('No events found');
    expect(element.textContent).toContain(
      'There are currently no events available.',
    );
  });
});
